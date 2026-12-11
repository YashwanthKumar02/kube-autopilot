package main

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	promv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

var psGVR = schema.GroupVersionResource{Group: "platform.autopilot.dev", Version: "v1alpha1", Resource: "platformservices"}

const (
	labelName   = "app.kubernetes.io/name" // set by the operator on every pod it creates
	maxLogLines = 500
	maxLogBytes = 32 << 10
	maxEvents   = 50
	promTimeout = 10 * time.Second
	defaultTail = 100
)

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// promTemplates are the only PromQL the model can run. %[1]s is the series selector,
// %[2]s the namespace, %[3]s the service name, all taken from a PlatformService that exists.
var promTemplates = map[string]string{
	"error_ratio_5m":         `autopilot:sli_errors:ratio_rate5m{%[1]s}`,
	"error_ratio_1h":         `autopilot:sli_errors:ratio_rate1h{%[1]s}`,
	"burn_rate_1h":           `autopilot:sli_errors:ratio_rate1h{%[1]s} / on(namespace, service) (1 - autopilot:slo_target:ratio{%[1]s})`,
	"burn_rate_6h":           `autopilot:sli_errors:ratio_rate6h{%[1]s} / on(namespace, service) (1 - autopilot:slo_target:ratio{%[1]s})`,
	"error_budget_remaining": `autopilot:error_budget_remaining:ratio{%[1]s}`,
	"latency_p99_seconds":    `autopilot:latency_p99_seconds:rate5m{%[1]s}`,
	"request_rate_by_code":   `sum by (code) (rate(http_requests_total{%[1]s}[5m]))`,
	"firing_alerts":          `ALERTS{alertstate="firing",namespace="%[2]s"}`,
	"pod_restarts":           `kube_pod_container_status_restarts_total{namespace="%[2]s",pod=~"%[3]s-[a-z0-9]+-[a-z0-9]+"}`,
}

type triage struct {
	kube     kubernetes.Interface
	dyn      dynamic.Interface
	prom     promv1.API
	runbooks string
}

// newServer registers every tool. All are read-only by construction: the clients only
// receive get/list calls (proved in tests) and the ServiceAccount can do nothing else.
func newServer(t *triage) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "kube-autopilot-triage", Version: "0.1.0"}, nil)
	addTool(s, "list_platform_services", "List every PlatformService with team, image, Ready and error budget.", t.listServices)
	addTool(s, "get_service_status", "Spec, conditions, Deployment, pods (phase, restarts, waiting/terminated reasons), HPA and env var names (values hidden) for one service.", t.serviceStatus)
	addTool(s, "get_pod_events", "Recent Kubernetes events for a service's Deployment, ReplicaSets, pods and HPA, newest last.", t.podEvents)
	addTool(s, "get_pod_logs", fmt.Sprintf("Tail of a pod's logs (max %d lines, %d KiB). Pod must belong to the service; defaults to its first pod.", maxLogLines, maxLogBytes>>10), t.podLogs)
	addTool(s, "query_prometheus", "Run one allow-listed PromQL template for a service. query is one of: "+strings.Join(templateNames(), ", ")+".", t.queryPrometheus)
	addTool(s, "search_runbooks", "Keyword search over the team runbooks; returns the two best matches.", t.searchRunbooks)
	return s
}

// addTool marks the tool read-only and passes every result, errors included, through redact.
func addTool[In any](s *mcp.Server, name, desc string, fn func(context.Context, In) (string, error)) {
	closedWorld := false
	tool := &mcp.Tool{Name: name, Description: desc,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld}}
	mcp.AddTool(s, tool, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		text, err := fn(ctx, in)
		res := &mcp.CallToolResult{}
		if err != nil {
			text, res.IsError = "error: "+err.Error(), true
		}
		res.Content = []mcp.Content{&mcp.TextContent{Text: redact(text)}}
		return res, nil, nil
	})
}

func templateNames() []string {
	names := make([]string, 0, len(promTemplates))
	for n := range promTemplates {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

type noArgs struct{}

type serviceArg struct {
	Service string `json:"service" jsonschema:"PlatformService name, e.g. checkout"`
}

type logsArgs struct {
	Service   string `json:"service" jsonschema:"PlatformService name"`
	Pod       string `json:"pod,omitempty" jsonschema:"pod name; empty means the service's first pod"`
	TailLines int64  `json:"tail_lines,omitempty" jsonschema:"lines from the end, 1-500, default 100"`
	Previous  bool   `json:"previous,omitempty" jsonschema:"logs of the previous (crashed) container"`
}

type promArgs struct {
	Service string `json:"service" jsonschema:"PlatformService name"`
	Query   string `json:"query" jsonschema:"template name, see tool description"`
}

type searchArgs struct {
	Query string `json:"query" jsonschema:"words to look for, e.g. 'OOMKilled memory'"`
}

// service resolves a name to its PlatformService and namespace (= spec.team). Every
// service-scoped tool starts here, so made-up names fail before any other call or query.
func (t *triage) service(ctx context.Context, name string) (*unstructured.Unstructured, string, error) {
	if !dnsLabel.MatchString(name) {
		return nil, "", fmt.Errorf("invalid service name %q", name)
	}
	ps, err := t.dyn.Resource(psGVR).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, "", err
	}
	team, _, _ := unstructured.NestedString(ps.Object, "spec", "team")
	if !dnsLabel.MatchString(team) {
		return nil, "", fmt.Errorf("service %q has invalid team %q", name, team)
	}
	return ps, team, nil
}

func condition(ps *unstructured.Unstructured, typ string) (status, reason, msg string) {
	conds, _, _ := unstructured.NestedSlice(ps.Object, "status", "conditions")
	for _, c := range conds {
		if m, ok := c.(map[string]any); ok && m["type"] == typ {
			return fmt.Sprint(m["status"]), fmt.Sprint(m["reason"]), fmt.Sprint(m["message"])
		}
	}
	return "Unknown", "", ""
}

func (t *triage) listServices(ctx context.Context, _ noArgs) (string, error) {
	list, err := t.dyn.Resource(psGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		return "", err
	}
	if len(list.Items) == 0 {
		return "No PlatformServices.", nil
	}
	var b strings.Builder
	for _, ps := range list.Items {
		team, _, _ := unstructured.NestedString(ps.Object, "spec", "team")
		image, _, _ := unstructured.NestedString(ps.Object, "spec", "image")
		budget, _, _ := unstructured.NestedString(ps.Object, "status", "errorBudgetRemaining")
		ready, _, _ := condition(&ps, "Ready")
		degraded, reason, _ := condition(&ps, "Degraded")
		fmt.Fprintf(&b, "%s team=%s image=%s ready=%s degraded=%s(%s) budget=%s\n", ps.GetName(), team, image, ready, degraded, reason, budget)
	}
	return b.String(), nil
}

func (t *triage) servicePods(ctx context.Context, ns, name string) ([]corev1.Pod, error) {
	pods, err := t.kube.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{LabelSelector: labelName + "=" + name})
	if err != nil {
		return nil, err
	}
	sort.Slice(pods.Items, func(i, j int) bool { return pods.Items[i].Name < pods.Items[j].Name })
	return pods.Items, nil
}

func (t *triage) serviceStatus(ctx context.Context, in serviceArg) (string, error) {
	ps, ns, err := t.service(ctx, in.Service)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	spec, _, _ := unstructured.NestedMap(ps.Object, "spec")
	fmt.Fprintf(&b, "PlatformService %s (namespace %s)\nspec: %v\n", in.Service, ns, spec)
	budget, _, _ := unstructured.NestedString(ps.Object, "status", "errorBudgetRemaining")
	fmt.Fprintf(&b, "errorBudgetRemaining: %s\n", budget)
	for _, typ := range []string{"Ready", "Degraded"} {
		s, r, m := condition(ps, typ)
		fmt.Fprintf(&b, "condition %s=%s reason=%s: %s\n", typ, s, r, m)
	}

	dep, err := t.kube.AppsV1().Deployments(ns).Get(ctx, in.Service, metav1.GetOptions{})
	if err != nil {
		fmt.Fprintf(&b, "deployment: %v\n", err)
	} else {
		fmt.Fprintf(&b, "deployment: replicas=%d updated=%d ready=%d available=%d unavailable=%d\n",
			dep.Status.Replicas, dep.Status.UpdatedReplicas, dep.Status.ReadyReplicas, dep.Status.AvailableReplicas, dep.Status.UnavailableReplicas)
		for _, c := range dep.Spec.Template.Spec.Containers {
			names := make([]string, 0, len(c.Env))
			for _, e := range c.Env {
				names = append(names, e.Name) // values may hold secrets: never returned
			}
			var limits []string
			for res, q := range c.Resources.Limits {
				limits = append(limits, fmt.Sprintf("%s=%s", res, q.String()))
			}
			sort.Strings(limits)
			fmt.Fprintf(&b, "container %s image=%s limits=%v env names=%v (values hidden)\n", c.Name, c.Image, limits, names)
		}
	}

	pods, err := t.servicePods(ctx, ns, in.Service)
	if err != nil {
		return "", err
	}
	for _, p := range pods {
		fmt.Fprintf(&b, "pod %s phase=%s\n", p.Name, p.Status.Phase)
		for _, cs := range p.Status.ContainerStatuses {
			fmt.Fprintf(&b, "  container %s ready=%t restarts=%d", cs.Name, cs.Ready, cs.RestartCount)
			if w := cs.State.Waiting; w != nil {
				fmt.Fprintf(&b, " waiting=%s (%s)", w.Reason, w.Message)
			}
			if lt := cs.LastTerminationState.Terminated; lt != nil {
				fmt.Fprintf(&b, " lastTerminated=%s exitCode=%d at %s", lt.Reason, lt.ExitCode, lt.FinishedAt.UTC().Format(time.RFC3339))
			}
			b.WriteString("\n")
		}
	}

	hpa, err := t.kube.AutoscalingV2().HorizontalPodAutoscalers(ns).Get(ctx, in.Service, metav1.GetOptions{})
	if err == nil {
		fmt.Fprintf(&b, "hpa: current=%d desired=%d min=%d max=%d\n", hpa.Status.CurrentReplicas, hpa.Status.DesiredReplicas, *hpa.Spec.MinReplicas, hpa.Spec.MaxReplicas)
	}
	return b.String(), nil
}

func (t *triage) podEvents(ctx context.Context, in serviceArg) (string, error) {
	_, ns, err := t.service(ctx, in.Service)
	if err != nil {
		return "", err
	}
	list, err := t.kube.CoreV1().Events(ns).List(ctx, metav1.ListOptions{})
	if err != nil {
		return "", err
	}
	var evs []corev1.Event
	for _, e := range list.Items {
		// Deployment is named <service>, its ReplicaSets and pods <service>-<hash>...
		if n := e.InvolvedObject.Name; n == in.Service || strings.HasPrefix(n, in.Service+"-") {
			evs = append(evs, e)
		}
	}
	when := func(e corev1.Event) time.Time {
		if !e.LastTimestamp.IsZero() {
			return e.LastTimestamp.Time
		}
		return e.EventTime.Time
	}
	sort.SliceStable(evs, func(i, j int) bool { return when(evs[i]).Before(when(evs[j])) })
	if len(evs) > maxEvents {
		evs = evs[len(evs)-maxEvents:]
	}
	if len(evs) == 0 {
		return "No events (Kubernetes keeps events for 1 hour).", nil
	}
	var b strings.Builder
	for _, e := range evs {
		fmt.Fprintf(&b, "%s %s %s/%s %s x%d: %s\n", when(e).UTC().Format(time.RFC3339), e.Type,
			e.InvolvedObject.Kind, e.InvolvedObject.Name, e.Reason, max(e.Count, 1), e.Message)
	}
	return b.String(), nil
}

func (t *triage) podLogs(ctx context.Context, in logsArgs) (string, error) {
	_, ns, err := t.service(ctx, in.Service)
	if err != nil {
		return "", err
	}
	pods, err := t.servicePods(ctx, ns, in.Service)
	if err != nil {
		return "", err
	}
	pod := in.Pod
	if pod == "" {
		if len(pods) == 0 {
			return "", fmt.Errorf("service %s has no pods", in.Service)
		}
		pod = pods[0].Name
	}
	if !containsPod(pods, pod) {
		return "", fmt.Errorf("pod %q does not belong to service %s", pod, in.Service)
	}
	tail := in.TailLines
	if tail <= 0 {
		tail = defaultTail
	}
	tail = min(tail, maxLogLines)
	limit := int64(maxLogBytes)
	rc, err := t.kube.CoreV1().Pods(ns).GetLogs(pod, &corev1.PodLogOptions{
		TailLines: &tail, LimitBytes: &limit, Previous: in.Previous}).Stream(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, maxLogBytes))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("logs of %s/%s (last %d lines, max %d KiB):\n%s", ns, pod, tail, maxLogBytes>>10, body), nil
}

func containsPod(pods []corev1.Pod, name string) bool {
	for _, p := range pods {
		if p.Name == name {
			return true
		}
	}
	return false
}

func (t *triage) queryPrometheus(ctx context.Context, in promArgs) (string, error) {
	tmpl, ok := promTemplates[in.Query]
	if !ok {
		return "", fmt.Errorf("unknown query %q; allowed: %s", in.Query, strings.Join(templateNames(), ", "))
	}
	_, ns, err := t.service(ctx, in.Service)
	if err != nil {
		return "", err
	}
	selector := fmt.Sprintf(`namespace="%s",service="%s"`, ns, in.Service)
	expr := fmt.Sprintf(tmpl, selector, ns, in.Service)
	ctx, cancel := context.WithTimeout(ctx, promTimeout)
	defer cancel()
	now := time.Now()
	val, warnings, _, err := t.prom.Query(ctx, expr, now)
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf("query: %s\nevaluated at: %s\nresult:\n%s", expr, now.UTC().Format(time.RFC3339), val)
	if s := val.String(); s == "" || s == "{}" {
		out += "(empty: no series match; the service may have no traffic or the window has no data yet)"
	}
	if len(warnings) > 0 {
		out += fmt.Sprintf("\nwarnings: %v", warnings)
	}
	return out, nil
}

func (t *triage) searchRunbooks(_ context.Context, in searchArgs) (string, error) {
	return searchRunbooks(t.runbooks, in.Query)
}
