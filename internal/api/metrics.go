package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "b2g_http_requests_total",
			Help: "Total de requisicoes HTTP processadas pela b2g-api por rota e status.",
		},
		[]string{"method", "route", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "b2g_http_request_duration_seconds",
			Help:    "Latencia das requisicoes HTTP da b2g-api em segundos.",
			Buckets: []float64{0.002, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0},
		},
		[]string{"method", "route"},
	)
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func normalizeRoute(path string) string {
	switch {
	case path == "/", path == "/healthz", path == "/metrics":
		return path
	case strings.HasPrefix(path, "/api/v1/region/tenders"):
		return "/api/v1/region/tenders"
	case strings.HasPrefix(path, "/api/v1/prices/curve"):
		return "/api/v1/prices/curve"
	case strings.HasPrefix(path, "/api/v1/prices/search"):
		return "/api/v1/prices/search"
	case strings.HasPrefix(path, "/api/v1/competitors/"):
		return "/api/v1/competitors/:cnpj"
	case strings.HasPrefix(path, "/api/v1/organs/"):
		return "/api/v1/organs/:ibge/fiscal"
	case strings.HasPrefix(path, "/api/v1/tenants/") && strings.HasSuffix(path, "/alerts"):
		return "/api/v1/tenants/:id/alerts"
	case strings.HasPrefix(path, "/api/v1/tenants/") && strings.HasSuffix(path, "/catalog"):
		return "/api/v1/tenants/:id/catalog"
	case strings.HasPrefix(path, "/api/v1/pre-edital/"):
		return "/api/v1/pre-edital/expiring"
	case strings.HasPrefix(path, "/api/v1/saude/"):
		return "/api/v1/saude/intelligence"
	case path == "/api/v1/auth/login", path == "/api/v1/auth/logout", path == "/api/v1/auth/me":
		return path
	case strings.HasPrefix(path, "/api/v1/admin/users"):
		return "/api/v1/admin/users"
	default:
		return "other"
	}
}

func metricsHandler() http.Handler {
	return promhttp.Handler()
}

func instrumentHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		route := normalizeRoute(r.URL.Path)
		httpRequestsTotal.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
		httpRequestDuration.WithLabelValues(r.Method, route).Observe(time.Since(start).Seconds())
	})
}
