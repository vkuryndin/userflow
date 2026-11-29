package metrics

import (
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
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

// HTTP handlers use the writer synchronously; its lifetime ends with ServeHTTP.
// Clear references before returning it to the pool.
var statusWriterPool = sync.Pool{New: func() any { return new(statusWriter) }}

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

// WriteString preserves the optional fast path used by io.WriteString.
func (w *statusWriter) WriteString(s string) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}
	return io.WriteString(w.ResponseWriter, s)
}

type responseMetrics struct {
	requests prometheus.Counter
	errors   prometheus.Counter
}

// WrapMethod is used by routes with a fixed method and endpoint. Metric handles
// are resolved only when a status is first observed, without creating unused
// series (for example, a 429 series before any rejection).
func (m *Metrics) WrapMethod(endpoint, method string, next http.Handler) http.Handler {
	var durationOnce sync.Once
	var duration prometheus.Observer
	var statuses [600]atomic.Pointer[responseMetrics]
	return wrap(next, func(_ string, status int, start time.Time) {
		if status < 100 || status >= len(statuses) {
			m.record(method, endpoint, status, start)
			return
		}
		entry := statuses[status].Load()
		if entry == nil {
			label := strconv.Itoa(status)
			entry = &responseMetrics{requests: m.requests.WithLabelValues(method, endpoint, label)}
			if status >= 400 {
				entry.errors = m.errors.WithLabelValues(method, endpoint, label)
			}
			if !statuses[status].CompareAndSwap(nil, entry) {
				entry = statuses[status].Load()
			}
		}
		entry.requests.Inc()
		durationOnce.Do(func() { duration = m.duration.WithLabelValues(method, endpoint) })
		duration.Observe(time.Since(start).Seconds())
		if entry.errors != nil {
			entry.errors.Inc()
		}
	})
}

func (m *Metrics) record(method, endpoint string, status int, start time.Time) {
	label := strconv.Itoa(status)
	m.requests.WithLabelValues(method, endpoint, label).Inc()
	m.duration.WithLabelValues(method, endpoint).Observe(time.Since(start).Seconds())
	if status >= 400 {
		m.errors.WithLabelValues(method, endpoint, label).Inc()
	}
}

// Wrap handles routes whose request method is not known at registration time.
func (m *Metrics) Wrap(endpoint string, next http.Handler) http.Handler {
	return wrap(next, func(method string, status int, start time.Time) {
		switch method {
		case "GET", "POST", "PUT", "DELETE", "HEAD", "OPTIONS", "PATCH":
		default:
			method = "OTHER"
		}
		m.record(method, endpoint, status, start)
	})
}

func wrap(next http.Handler, record func(string, int, time.Time)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := statusWriterPool.Get().(*statusWriter)
		sw.ResponseWriter = w
		sw.status = 0
		defer func() {
			status := sw.status
			if status == 0 {
				status = http.StatusOK
			}
			sw.ResponseWriter = nil
			sw.status = 0
			statusWriterPool.Put(sw)
			record(r.Method, status, start)
		}()
		next.ServeHTTP(sw, r)
	})
}
