// Command app is the kube-autopilot sample service: one HTTP endpoint, Prometheus metrics,
// probe endpoints, and faults injected through environment variables.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metric names and labels are the contract with the operator's SLO rules.
var (
	requests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Requests to the service endpoint, by HTTP status code.",
	}, []string{"code"})
	duration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name: "http_request_duration_seconds",
		Help: "Latency of requests to the service endpoint.",
		// 0.3 is a bucket edge so the default 300 ms latency target is measured exactly.
		Buckets: []float64{.005, .01, .025, .05, .1, .25, .3, .5, 1, 2.5, 5},
	})
)

// faults are read once at startup; `kubectl set env` restarts the pods with new values.
type faults struct {
	errorRate float64       // ERROR_RATE: fraction of requests answered with 500, 0..1
	latency   time.Duration // LATENCY_MS: delay added to every request
	notReady  bool          // FAIL_READINESS=true: /readyz answers 503
	allocMB   int           // ALLOC_MB: memory allocated and held at startup
}

func faultsFromEnv(getenv func(string) string) (faults, error) {
	var f faults
	if v := getenv("ERROR_RATE"); v != "" {
		rate, err := strconv.ParseFloat(v, 64)
		if err != nil || rate < 0 || rate > 1 {
			return f, fmt.Errorf("ERROR_RATE must be a number from 0 to 1, got %q", v)
		}
		f.errorRate = rate
	}
	if v := getenv("LATENCY_MS"); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil || ms < 0 {
			return f, fmt.Errorf("LATENCY_MS must be a non-negative integer, got %q", v)
		}
		f.latency = time.Duration(ms) * time.Millisecond
	}
	if v := getenv("FAIL_READINESS"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return f, fmt.Errorf("FAIL_READINESS must be true or false, got %q", v)
		}
		f.notReady = b
	}
	if v := getenv("ALLOC_MB"); v != "" {
		mb, err := strconv.Atoi(v)
		if err != nil || mb < 0 {
			return f, fmt.Errorf("ALLOC_MB must be a non-negative integer, got %q", v)
		}
		f.allocMB = mb
	}
	return f, nil
}

// allocate writes to every page so the memory is really used (counted against the
// container limit), not just reserved.
func allocate(mb int) []byte {
	b := make([]byte, mb<<20)
	for i := 0; i < len(b); i += 4096 {
		b[i] = 1
	}
	return b
}

// serve answers the service endpoint and records the two SLI metrics. random is injected
// so tests can decide which requests fail.
func serve(f faults, random func() float64) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		start := time.Now()
		time.Sleep(f.latency)
		code := http.StatusOK
		if random() < f.errorRate {
			code = http.StatusInternalServerError
		}
		w.WriteHeader(code)
		_, _ = fmt.Fprintln(w, http.StatusText(code)) // client went away: nothing to do
		requests.WithLabelValues(strconv.Itoa(code)).Inc()
		duration.Observe(time.Since(start).Seconds())
	}
}

func newMux(f faults) *http.ServeMux {
	ok := func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprintln(w, "ok") }
	mux := http.NewServeMux()
	mux.Handle("/", serve(f, rand.Float64))
	mux.HandleFunc("/healthz", ok)                                           // liveness: the process can answer at all
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) { // readiness: it can take traffic
		if f.notReady {
			http.Error(w, "not ready (FAIL_READINESS)", http.StatusServiceUnavailable)
			return
		}
		ok(w, r)
	})
	mux.Handle("/metrics", promhttp.Handler())
	return mux
}

func main() {
	f, err := faultsFromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("allocating %d MiB", f.allocMB)
	ballast := allocate(f.allocMB)
	defer runtime.KeepAlive(ballast) // hold ALLOC_MB until exit; otherwise the GC may free it
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	srv := &http.Server{Addr: ":" + port, Handler: newMux(f), ReadHeaderTimeout: 5 * time.Second}

	// On SIGTERM (pod deletion) finish in-flight requests before exiting.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	log.Printf("listening on :%s, error rate %.2f, added latency %s, fail readiness %t", port, f.errorRate, f.latency, f.notReady)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
