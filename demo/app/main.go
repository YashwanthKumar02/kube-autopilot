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
	return f, nil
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
		fmt.Fprintln(w, http.StatusText(code))
		requests.WithLabelValues(strconv.Itoa(code)).Inc()
		duration.Observe(time.Since(start).Seconds())
	}
}

func newMux(f faults) *http.ServeMux {
	ok := func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") }
	mux := http.NewServeMux()
	mux.Handle("/", serve(f, rand.Float64))
	mux.HandleFunc("/healthz", ok) // liveness: the process can answer at all
	mux.HandleFunc("/readyz", ok)  // readiness: it can take traffic
	mux.Handle("/metrics", promhttp.Handler())
	return mux
}

func main() {
	f, err := faultsFromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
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

	log.Printf("listening on :%s, error rate %.2f, added latency %s", port, f.errorRate, f.latency)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
