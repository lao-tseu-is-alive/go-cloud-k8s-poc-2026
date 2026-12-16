package observability

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/version"
)

// MetricsNamespace prefixes every goeland metric (GLD-010).
const MetricsNamespace = "goeland"

// MetricDesc describes a goeland metric.
func MetricDesc(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc(prometheus.BuildFQName(MetricsNamespace, "", name), help, labels, nil)
}

var (
	poolAcquiredDesc    = MetricDesc("db_pool_acquired_connections", "Connections in use.")
	poolIdleDesc        = MetricDesc("db_pool_idle_connections", "Idle connections.")
	poolTotalDesc       = MetricDesc("db_pool_total_connections", "Open connections.")
	poolMaxDesc         = MetricDesc("db_pool_max_connections", "Maximum pool size.")
	poolAcquiresDesc    = MetricDesc("db_pool_acquires_total", "Connections acquired from the pool.")
	poolEmptyAcqDesc    = MetricDesc("db_pool_empty_acquires_total", "Acquires that waited because the pool was empty.")
	poolCanceledAcqDesc = MetricDesc("db_pool_canceled_acquires_total", "Acquires canceled by their context.")
	poolAcquireDurDesc  = MetricDesc("db_pool_acquire_duration_seconds_total", "Time spent acquiring connections.")
)

// ProcessCollectors are the metrics every goeland process serves: the Go
// runtime and process, the build and the database pool.
func ProcessCollectors(pool *pgxpool.Pool) []prometheus.Collector {
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: MetricsNamespace, Name: "build_info", Help: "Version and revision of the running process (always 1).",
	}, []string{"version", "revision"})
	build.WithLabelValues(version.Version, version.Revision).Set(1)
	return []prometheus.Collector{
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		build,
		poolCollector{pool: pool},
	}
}

// RegistryOf registers the collectors in a new registry.
func RegistryOf(cs ...prometheus.Collector) (*prometheus.Registry, error) {
	registry := prometheus.NewRegistry()
	for _, c := range cs {
		if err := registry.Register(c); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

// MetricsHandler serves the registry in the Prometheus exposition format on
// GET /metrics.
func MetricsHandler(registry *prometheus.Registry, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{
		ErrorLog: slog.NewLogLogger(log.Handler(), slog.LevelWarn), Registry: registry,
	}))
	return mux
}

// poolCollector reports the pgx pool statistics (formerly on /health).
type poolCollector struct {
	pool *pgxpool.Pool
}

// Describe sends the pool metric descriptions.
func (poolCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{poolAcquiredDesc, poolIdleDesc, poolTotalDesc, poolMaxDesc,
		poolAcquiresDesc, poolEmptyAcqDesc, poolCanceledAcqDesc, poolAcquireDurDesc} {
		ch <- d
	}
}

// Collect reads the pool statistics.
func (c poolCollector) Collect(ch chan<- prometheus.Metric) {
	stat := c.pool.Stat()
	ch <- prometheus.MustNewConstMetric(poolAcquiredDesc, prometheus.GaugeValue, float64(stat.AcquiredConns()))
	ch <- prometheus.MustNewConstMetric(poolIdleDesc, prometheus.GaugeValue, float64(stat.IdleConns()))
	ch <- prometheus.MustNewConstMetric(poolTotalDesc, prometheus.GaugeValue, float64(stat.TotalConns()))
	ch <- prometheus.MustNewConstMetric(poolMaxDesc, prometheus.GaugeValue, float64(stat.MaxConns()))
	ch <- prometheus.MustNewConstMetric(poolAcquiresDesc, prometheus.CounterValue, float64(stat.AcquireCount()))
	ch <- prometheus.MustNewConstMetric(poolEmptyAcqDesc, prometheus.CounterValue, float64(stat.EmptyAcquireCount()))
	ch <- prometheus.MustNewConstMetric(poolCanceledAcqDesc, prometheus.CounterValue, float64(stat.CanceledAcquireCount()))
	ch <- prometheus.MustNewConstMetric(poolAcquireDurDesc, prometheus.CounterValue, stat.AcquireDuration().Seconds())
}
