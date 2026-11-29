package metrics

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	registry    *prometheus.Registry
	requests    *prometheus.CounterVec
	duration    *prometheus.HistogramVec
	errors      *prometheus.CounterVec
	auditErrors prometheus.Counter
}

func New() *Metrics {
	m := &Metrics{
		registry:    prometheus.NewRegistry(),
		requests:    prometheus.NewCounterVec(prometheus.CounterOpts{Name: "http_requests_total", Help: "Total HTTP requests."}, []string{"method", "endpoint", "status"}),
		duration:    prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "http_request_duration_seconds", Help: "HTTP request duration in seconds.", Buckets: []float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5}}, []string{"method", "endpoint"}),
		errors:      prometheus.NewCounterVec(prometheus.CounterOpts{Name: "http_errors_total", Help: "HTTP responses with status 4xx or 5xx."}, []string{"method", "endpoint", "status"}),
		auditErrors: prometheus.NewCounter(prometheus.CounterOpts{Name: "audit_storage_errors_total", Help: "Failed asynchronous audit writes."}),
	}
	m.registry.MustRegister(m.requests, m.duration, m.errors, m.auditErrors, prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}
func (m *Metrics) AuditError() { m.auditErrors.Inc() }

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
		w.ResponseWriter.WriteHeader(status)
	}
}
func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(b)
}

func (m *Metrics) Wrap(endpoint string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		method := r.Method
		switch method {
		case "GET", "POST", "PUT", "DELETE", "HEAD", "OPTIONS", "PATCH":
		default:
			method = "OTHER"
		}
		defer func() {
			status := sw.status
			if status == 0 {
				status = http.StatusOK
			}
			label := strconv.Itoa(status)
			m.requests.WithLabelValues(method, endpoint, label).Inc()
			m.duration.WithLabelValues(method, endpoint).Observe(time.Since(start).Seconds())
			if status >= 400 {
				m.errors.WithLabelValues(method, endpoint, label).Inc()
			}
		}()
		next.ServeHTTP(sw, r)
	})
}
