package main

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	promv1 "github.com/prometheus/client_golang/api/prometheus/v1"
	"github.com/prometheus/common/model"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynfake "k8s.io/client-go/dynamic/fake"
	kubefake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// fakeProm implements only Query; calling any other promv1.API method panics (nil embed).
type fakeProm struct {
	promv1.API
	queries []string
}

func (f *fakeProm) Query(_ context.Context, q string, _ time.Time, _ ...promv1.Option) (model.Value, promv1.Warnings, promv1.Infos, error) {
	f.queries = append(f.queries, q)
	return model.Vector{{Metric: model.Metric{"service": "checkout"}, Value: 0.042}}, nil, nil, nil
}

type fixture struct {
	kube    *kubefake.Clientset
	dyn     *dynfake.FakeDynamicClient
	prom    *fakeProm
	session *mcp.ClientSession
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ns := "payments"
	labels := map[string]string{labelName: "checkout"}
	minR := int32(2)
	kube := kubefake.NewClientset(
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "checkout-abc", Namespace: ns, Labels: labels},
			Status: corev1.PodStatus{Phase: corev1.PodRunning, ContainerStatuses: []corev1.ContainerStatus{{
				Name: "app", RestartCount: 3,
				LastTerminationState: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Reason: "OOMKilled", ExitCode: 137}},
			}}}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "other-xyz", Namespace: ns, Labels: map[string]string{labelName: "other"}}},
		&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: ns},
			Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{
				Name: "app", Image: "demo:dev", Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("128Mi")}}, Env: []corev1.EnvVar{{Name: "DB_PASSWORD", Value: "hunter2"}},
			}}}}}},
		&autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: metav1.ObjectMeta{Name: "checkout", Namespace: ns},
			Spec: autoscalingv2.HorizontalPodAutoscalerSpec{MinReplicas: &minR, MaxReplicas: 6}},
		&corev1.Event{ObjectMeta: metav1.ObjectMeta{Name: "e1", Namespace: ns},
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "checkout-abc"}, Reason: "BackOff",
			Message: "Back-off restarting failed container", Type: "Warning", LastTimestamp: metav1.Now()},
		&corev1.Event{ObjectMeta: metav1.ObjectMeta{Name: "e2", Namespace: ns},
			InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "other-xyz"}, Reason: "Pulled"},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: ns}, StringData: map[string]string{"password": "hunter2"}},
	)
	ps := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "platform.autopilot.dev/v1alpha1", "kind": "PlatformService",
		"metadata": map[string]any{"name": "checkout"},
		"spec":     map[string]any{"team": "payments", "image": "demo:dev"},
		"status": map[string]any{"errorBudgetRemaining": "42.0%", "conditions": []any{
			map[string]any{"type": "Ready", "status": "True", "reason": "RolledOut", "message": "2/2 pods available"}}},
	}}
	dyn := dynfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{psGVR: "PlatformServiceList"}, ps)
	prom := &fakeProm{}

	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	srv := newServer(&triage{kube: kube, dyn: dyn, prom: prom, runbooks: "../docs/runbooks"})
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &fixture{kube: kube, dyn: dyn, prom: prom, session: session}
}

func (f *fixture) call(t *testing.T, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := f.session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

// TestNoToolMutatesCluster calls every tool, every Prometheus template included, and
// asserts the Kubernetes clients only ever saw get and list, and never touched Secrets.
func TestNoToolMutatesCluster(t *testing.T) {
	f := newFixture(t)
	tools, err := f.session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s is not marked readOnlyHint", tool.Name)
		}
	}
	slices.Sort(names)
	// A new tool must be added here, so it can't skip the calls below.
	want := []string{"get_pod_events", "get_pod_logs", "get_service_status", "list_platform_services", "query_prometheus", "search_runbooks"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}

	calls := []struct {
		name string
		args map[string]any
	}{
		{"list_platform_services", map[string]any{}},
		{"get_service_status", map[string]any{"service": "checkout"}},
		{"get_pod_events", map[string]any{"service": "checkout"}},
		{"get_pod_logs", map[string]any{"service": "checkout"}},
		{"get_pod_logs", map[string]any{"service": "checkout", "pod": "checkout-abc", "previous": true, "tail_lines": 9999}},
		{"search_runbooks", map[string]any{"query": "OOMKilled"}},
	}
	for _, q := range templateNames() {
		calls = append(calls, struct {
			name string
			args map[string]any
		}{"query_prometheus", map[string]any{"service": "checkout", "query": q}})
	}
	for _, c := range calls {
		if text, isErr := f.call(t, c.name, c.args); isErr {
			t.Errorf("%s %v failed: %s", c.name, c.args, text)
		}
	}

	actions := append(f.kube.Actions(), f.dyn.Actions()...)
	if len(actions) == 0 {
		t.Fatal("no API calls recorded")
	}
	for _, a := range actions {
		if v := a.GetVerb(); v != "get" && v != "list" {
			t.Errorf("mutating call: %s %s", v, a.GetResource().Resource)
		}
		if a.GetResource().Resource == "secrets" {
			t.Errorf("read secrets: %v", a)
		}
	}
	if got := len(f.prom.queries); got != len(promTemplates) {
		t.Errorf("prometheus queries = %d, want %d", got, len(promTemplates))
	}
}

func TestStatusShowsFailuresButHidesEnvValues(t *testing.T) {
	f := newFixture(t)
	text, isErr := f.call(t, "get_service_status", map[string]any{"service": "checkout"})
	if isErr {
		t.Fatal(text)
	}
	for _, want := range []string{"DB_PASSWORD", "lastTerminated=OOMKilled exitCode=137", "restarts=3", "limits=[memory=128Mi]", "Ready=True", "42.0%", "hpa: current=0 desired=0 min=2 max=6"} {
		if !strings.Contains(text, want) {
			t.Errorf("status missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "hunter2") {
		t.Errorf("env value leaked:\n%s", text)
	}
	if strings.Contains(text, "other-xyz") {
		t.Errorf("other service's pod listed:\n%s", text)
	}
}

func TestEventsAreScopedToService(t *testing.T) {
	f := newFixture(t)
	text, _ := f.call(t, "get_pod_events", map[string]any{"service": "checkout"})
	if !strings.Contains(text, "Pod/checkout-abc BackOff") || strings.Contains(text, "other-xyz") {
		t.Errorf("events:\n%s", text)
	}
}

func TestRejectsBadInput(t *testing.T) {
	f := newFixture(t)
	cases := []struct {
		name    string
		tool    string
		args    map[string]any
		wantErr string
	}{
		{"unknown template", "query_prometheus", map[string]any{"service": "checkout", "query": "up"}, "unknown query"},
		{"unknown service", "query_prometheus", map[string]any{"service": "nope", "query": "error_ratio_5m"}, "not found"},
		{"PromQL injection", "query_prometheus", map[string]any{"service": `checkout"} or vector(1) #`, "query": "error_ratio_5m"}, "invalid service name"},
		{"pod of another service", "get_pod_logs", map[string]any{"service": "checkout", "pod": "other-xyz"}, "does not belong"},
		{"unknown service status", "get_service_status", map[string]any{"service": "nope"}, "not found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			text, isErr := f.call(t, c.tool, c.args)
			if !isErr || !strings.Contains(text, c.wantErr) {
				t.Errorf("got isError=%t %q, want error containing %q", isErr, text, c.wantErr)
			}
		})
	}
	if len(f.prom.queries) != 0 {
		t.Errorf("rejected input still reached Prometheus: %v", f.prom.queries)
	}
}

func TestPrometheusTemplateUsesVerifiedNames(t *testing.T) {
	f := newFixture(t)
	text, _ := f.call(t, "query_prometheus", map[string]any{"service": "checkout", "query": "burn_rate_1h"})
	want := `autopilot:sli_errors:ratio_rate1h{namespace="payments",service="checkout"} / on(namespace, service) (1 - autopilot:slo_target:ratio{namespace="payments",service="checkout"})`
	if len(f.prom.queries) != 1 || f.prom.queries[0] != want {
		t.Errorf("query = %v, want %s", f.prom.queries, want)
	}
	if !strings.Contains(text, "0.042") {
		t.Errorf("result missing value:\n%s", text)
	}
}

func TestLogsAreCapped(t *testing.T) {
	f := newFixture(t)
	f.call(t, "get_pod_logs", map[string]any{"service": "checkout", "tail_lines": 100000})
	for _, a := range f.kube.Actions() {
		if g, ok := a.(k8stesting.GenericAction); ok && a.GetSubresource() == "log" {
			opts := g.GetValue().(*corev1.PodLogOptions)
			if *opts.TailLines != maxLogLines || *opts.LimitBytes != maxLogBytes {
				t.Errorf("log options tail=%d bytes=%d", *opts.TailLines, *opts.LimitBytes)
			}
			return
		}
	}
	t.Fatal("no log request recorded")
}

func TestSearchRunbooks(t *testing.T) {
	out, err := searchRunbooks("../docs/runbooks", "pods OOMKilled exit code 137")
	if err != nil || !strings.HasPrefix(out, "=== oomkilled.md") {
		t.Errorf("got %v %.80q", err, out)
	}
	// Every alert the operator creates must lead to at least one runbook.
	for _, alert := range []string{"ErrorBudgetBurnFast", "ErrorBudgetBurnSlow", "LatencyP99High", "PodsUnavailable", "ContainerRestarting"} {
		if out, _ := searchRunbooks("../docs/runbooks", alert); !strings.HasPrefix(out, "===") {
			t.Errorf("no runbook for alert %s", alert)
		}
	}
	out, _ = searchRunbooks("../docs/runbooks", "zzzqqq")
	if !strings.HasPrefix(out, "No runbook matched") {
		t.Errorf("got %.80q", out)
	}
}

func TestRedact(t *testing.T) {
	cases := map[string]string{
		"password=hunter2 ok":                    "password=[REDACTED] ok",
		`{"api_key": "abc123"}`:                  `{"api_key": "[REDACTED]"}`,
		"Authorization: Bearer abc.def-ghi":      "Authorization: Bearer [REDACTED]",
		"key AKIAABCDEFGHIJKLMNOP used":          "key [REDACTED-AWS-KEY] used",
		"jwt eyJhbGciOi.eyJzdWIiOi.c2lnbmF0dXJl": "jwt [REDACTED-JWT]",
		"GET / 200 12ms":                         "GET / 200 12ms",
	}
	for in, want := range cases {
		if got := redact(in); got != want {
			t.Errorf("redact(%q) = %q, want %q", in, got, want)
		}
	}
}
