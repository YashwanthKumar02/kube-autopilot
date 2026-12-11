package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestFaultsFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

	f, err := faultsFromEnv(env(map[string]string{"ERROR_RATE": "0.25", "LATENCY_MS": "40"}))
	if err != nil || f.errorRate != 0.25 || f.latency != 40*time.Millisecond {
		t.Fatalf("got %+v, %v", f, err)
	}
	if f, err := faultsFromEnv(env(nil)); err != nil || f != (faults{}) {
		t.Fatalf("no env must mean no faults, got %+v, %v", f, err)
	}
	f, err = faultsFromEnv(env(map[string]string{"FAIL_READINESS": "true", "ALLOC_MB": "200"}))
	if err != nil || !f.notReady || f.allocMB != 200 {
		t.Fatalf("got %+v, %v", f, err)
	}
	for _, bad := range []map[string]string{{"ERROR_RATE": "1.5"}, {"ERROR_RATE": "x"}, {"LATENCY_MS": "-1"},
		{"FAIL_READINESS": "maybe"}, {"ALLOC_MB": "-5"}} {
		if _, err := faultsFromEnv(env(bad)); err == nil {
			t.Errorf("%v must be rejected", bad)
		}
	}
}

func TestServeInjectsErrorsAndRecordsMetrics(t *testing.T) {
	ok0, fail0 := testutil.ToFloat64(requests.WithLabelValues("200")), testutil.ToFloat64(requests.WithLabelValues("500"))
	h := serve(faults{errorRate: 0.5}, func() func() float64 {
		draws := []float64{0.1, 0.9, 0.4, 0.7} // below 0.5 fails: fail, ok, fail, ok
		return func() float64 { d := draws[0]; draws = draws[1:]; return d }
	}())

	codes := []int{}
	for range 4 {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		codes = append(codes, rec.Code)
	}
	if want := []int{500, 200, 500, 200}; !slices.Equal(codes, want) {
		t.Fatalf("codes %v, want %v", codes, want)
	}
	if got := testutil.ToFloat64(requests.WithLabelValues("200")) - ok0; got != 2 {
		t.Errorf("200 counter grew by %v, want 2", got)
	}
	if got := testutil.ToFloat64(requests.WithLabelValues("500")) - fail0; got != 2 {
		t.Errorf("500 counter grew by %v, want 2", got)
	}
}

func TestServeAddsLatency(t *testing.T) {
	rec := httptest.NewRecorder()
	start := time.Now()
	serve(faults{latency: 50 * time.Millisecond}, func() float64 { return 1 })(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if took := time.Since(start); took < 50*time.Millisecond {
		t.Fatalf("request took %s, want at least 50ms", took)
	}
}

func TestMuxExposesProbesAndMetrics(t *testing.T) {
	srv := httptest.NewServer(newMux(faults{}))
	defer srv.Close()
	for _, path := range []string{"/healthz", "/readyz", "/"} {
		if res, err := http.Get(srv.URL + path); err != nil || res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %v %v", path, res, err)
		}
	}
	res, err := http.Get(srv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"http_requests_total", "http_request_duration_seconds_bucket"} {
		if !strings.Contains(string(body), name) {
			t.Errorf("/metrics is missing %s", name)
		}
	}
}

func TestReadinessFault(t *testing.T) {
	srv := httptest.NewServer(newMux(faults{notReady: true}))
	defer srv.Close()
	for path, want := range map[string]int{"/readyz": http.StatusServiceUnavailable, "/healthz": http.StatusOK} {
		if res, err := http.Get(srv.URL + path); err != nil || res.StatusCode != want {
			t.Errorf("GET %s: %v %v, want %d", path, res, err, want)
		}
	}
}

func TestAllocate(t *testing.T) {
	if b := allocate(2); len(b) != 2<<20 || b[4096] != 1 {
		t.Fatalf("len %d", len(b))
	}
}
