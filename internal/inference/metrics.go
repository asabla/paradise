package inference

import (
	"net/http"
	"time"

	"github.com/asabla/paradise/internal/identity"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Each registry belongs to one gateway process. Series use only fixed operation
// outcomes and token kinds. Project/run IDs and user content never become labels.
type metrics struct {
	reader   string
	duration *prometheus.HistogramVec
	tokens   *prometheus.CounterVec
	missing  prometheus.Counter
	handler  http.Handler
}

func newMetrics(subject string) *metrics {
	reg := prometheus.NewRegistry()
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "paradise_model_request_duration_seconds", Help: "Elapsed time after an authorized, validated request selects the configured model.",
		Buckets: []float64{0.01, 0.05, 0.1, 0.5, 1, 5, 15, 30, 60, 90},
	}, []string{"outcome"})
	tokens := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "paradise_model_tokens_total", Help: "Validated token usage reported by the configured model backend."}, []string{"kind"})
	missing := prometheus.NewCounter(prometheus.CounterOpts{Name: "paradise_model_usage_unavailable_total", Help: "Successful responses without a complete usage report."})
	reg.MustRegister(duration, tokens, missing)
	return &metrics{subject, duration, tokens, missing, promhttp.HandlerFor(reg, promhttp.HandlerOpts{})}
}

func (m *metrics) serve(w http.ResponseWriter, r *http.Request) {
	p, ok := identity.Caller(r.Context())
	if !ok || p.Subject != m.reader {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	m.handler.ServeHTTP(w, r)
}

func (m *metrics) observe(start time.Time, outcome string, usage *modelUsage) {
	if m == nil {
		return
	}
	m.duration.WithLabelValues(outcome).Observe(time.Since(start).Seconds())
	if outcome != "succeeded" {
		return
	}
	if usage == nil || usage.Input == nil || usage.Output == nil {
		m.missing.Inc()
		return
	}
	m.tokens.WithLabelValues("input").Add(float64(*usage.Input))
	m.tokens.WithLabelValues("output").Add(float64(*usage.Output))
}
