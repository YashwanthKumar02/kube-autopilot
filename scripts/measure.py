#!/usr/bin/env python3
"""Measure one failure scenario end to end: break, detect, triage, fix, recover.

    python3 scripts/measure.py bad-image|readiness|errors|oom

Needs the cluster from `make up`, `make deploy-operator deploy-demo deploy-mcp`.
TTD and TTR come from Prometheus' own ALERTS series, sampled every 5 s:
  TTD = first time any checkout alert is firing  - time of `make demo-break`
  TTR = first time no checkout alert is firing   - time of `make demo-fix`
Writes docs/results/<scenario>-triage.md (raw MCP tool output) and appends a JSON
line to docs/results/measurements.jsonl. Uses only the Python standard library.
"""
import json
import os
import subprocess
import sys
import time
import urllib.parse
import urllib.request
from datetime import datetime, timezone

PROM, MCP = "http://localhost:9090", "http://localhost:8090/mcp"
SERVICE, STEP, TIMEOUT = "checkout", 5, 25 * 60
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FIRING = f'ALERTS{{service="{SERVICE}",alertstate="firing"}}'


def iso(t):
    return datetime.fromtimestamp(t, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def prom(path, **params):
    url = f"{PROM}/api/v1/{path}?{urllib.parse.urlencode(params)}"
    return json.load(urllib.request.urlopen(url, timeout=15))["data"]["result"]


def alerts(state=None):
    sel = f'service="{SERVICE}"' + (f',alertstate="{state}"' if state else "")
    return sorted({r["metric"]["alertname"] for r in prom("query", query=f"ALERTS{{{sel}}}")})


def wait_for(what, check):
    start = time.time()
    while time.time() - start < TIMEOUT:
        if (result := check()):
            return result
        time.sleep(STEP)
    sys.exit(f"timed out after {TIMEOUT}s waiting for {what}")


class MCPClient:
    def __init__(self):
        self.sid, self.id = None, 0
        self.rpc("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                "clientInfo": {"name": "measure", "version": "0"}})
        self.rpc("notifications/initialized", notify=True)

    def rpc(self, method, params=None, notify=False):
        body = {"jsonrpc": "2.0", "method": method, "params": params or {}}
        if not notify:
            self.id += 1
            body["id"] = self.id
        headers = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
        if self.sid:
            headers |= {"Mcp-Session-Id": self.sid, "MCP-Protocol-Version": "2025-06-18"}
        res = urllib.request.urlopen(urllib.request.Request(MCP, json.dumps(body).encode(), headers), timeout=30)
        self.sid = res.headers.get("Mcp-Session-Id") or self.sid
        for line in res.read().decode().splitlines():
            if line.startswith("data:"):
                return json.loads(line[5:])
        return None

    def call(self, name, **args):
        result = self.rpc("tools/call", {"name": name, "arguments": args})["result"]
        return ("ERROR: " if result.get("isError") else "") + result["content"][0]["text"]


def triage(scenario, fired):
    """Run the triage prompt's tool sequence and save every answer verbatim."""
    c = MCPClient()
    calls = [("list_platform_services", {}), ("get_service_status", {"service": SERVICE}),
             ("get_pod_events", {"service": SERVICE})]
    calls += [("query_prometheus", {"service": SERVICE, "query": q}) for q in
              ("firing_alerts", "request_rate_by_code", "error_ratio_5m", "burn_rate_1h", "pod_restarts")]
    status = c.call("get_service_status", service=SERVICE)
    pods = [line.split()[1] for line in status.splitlines() if line.startswith("pod ")]
    for pod in pods:  # newest pods are the broken ones; ask for each, previous container too
        calls.append(("get_pod_logs", {"service": SERVICE, "pod": pod, "tail_lines": 20}))
        if "lastTerminated=" in status:
            calls.append(("get_pod_logs", {"service": SERVICE, "pod": pod, "tail_lines": 20, "previous": True}))
    calls.append(("search_runbooks", {"query": " ".join(fired)}))
    out = [f"# Triage transcript: {scenario}\n\nAlerts firing: {', '.join(fired)}. "
           f"Captured {iso(time.time())} through the kube-autopilot MCP server.\n"]
    for name, args in calls:
        text = c.call(name, **args)
        if len(text) > 4000:  # events are oldest first: keep their end, everything else its start
            text = ("[earlier lines cut by measure.py]\n" + text[-4000:] if name == "get_pod_events"
                    else text[:4000] + "\n[truncated by measure.py]")
        out.append(f"## {name} {json.dumps(args)}\n\n```text\n{text.rstrip()}\n```\n")
    path = os.path.join(ROOT, "docs", "results", f"{scenario}-triage.md")
    with open(path, "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(out))
    return path


def make(target, scenario):
    subprocess.run(["make", "-C", ROOT, target, f"SCENARIO={scenario}"], check=True)


def main():
    sys.stdout.reconfigure(line_buffering=True)  # progress must show even if the run is killed
    scenario = sys.argv[1]
    print(f"[{iso(time.time())}] waiting for a quiet baseline (no {SERVICE} alerts, pending or firing)")
    wait_for("quiet baseline", lambda: not alerts())

    t_break = time.time()
    make("demo-break", scenario)
    print(f"[{iso(t_break)}] broke: {scenario}")
    fired = wait_for("an alert to fire", lambda: alerts("firing"))
    print(f"[{iso(time.time())}] firing: {fired}")
    transcript = triage(scenario, fired)
    print(f"triage saved to {transcript}")

    t_fix = time.time()
    make("demo-fix", scenario)
    print(f"[{iso(t_fix)}] fixed: {scenario}")
    wait_for("alerts to resolve", lambda: not alerts("firing"))
    time.sleep(2 * STEP)  # let the resolved sample land before reading history

    # Read the timeline back from Prometheus itself.
    series = prom("query_range", query=FIRING, start=t_break - STEP, end=time.time(), step=STEP)
    per_alert = {}
    for s in series:
        ts = [float(v[0]) for v in s["values"]]
        name = s["metric"]["alertname"]
        first, last = min(ts), max(ts)
        old = per_alert.get(name, (first, last))
        per_alert[name] = (min(first, old[0]), max(last, old[1]))
    detected = min(first for first, _ in per_alert.values())
    resolved = max(last for _, last in per_alert.values()) + STEP  # first sample with nothing firing
    row = {
        "scenario": scenario, "alerts": sorted(per_alert), "break": iso(t_break),
        "detected": iso(detected), "fix": iso(t_fix), "resolved": iso(resolved),
        "ttd_s": round(detected - t_break), "ttr_s": round(resolved - t_fix),
        "per_alert": {n: {"first_firing": iso(a), "last_firing": iso(b)} for n, (a, b) in per_alert.items()},
        "sample_step_s": STEP,
    }
    with open(os.path.join(ROOT, "docs", "results", "measurements.jsonl"), "a", encoding="utf-8", newline="\n") as f:
        f.write(json.dumps(row) + "\n")
    print(json.dumps(row, indent=2))


if __name__ == "__main__":
    main()
