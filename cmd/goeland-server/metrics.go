package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/caseexport"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/httpserver"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/observability"
)

// Prometheus metrics (GLD-010), served on their own listener
// (GOELAND_METRICS_ADDRESS), never on the public port. Labels stay bounded:
// a request is named by its RPC or by the route pattern that served it, never
// by its URL.

// backlogScrapeTimeout bounds the database reads of one scrape.
const backlogScrapeTimeout = 2 * time.Second

// newMetricsRegistry builds the registry served on the metrics listener: the
// Go runtime and process, the build, the database pool and the backlogs of the
// outbox, the case exports and the notification mails.
func newMetricsRegistry(pool *pgxpool.Pool, backlogs backlogCollector) (*prometheus.Registry, error) {
	return observability.RegistryOf(append(observability.ProcessCollectors(pool), backlogs)...)
}

// buildMetrics builds the metrics registry, the request metrics middleware of
// the public server (resolving the REST routes to their RPC) and the handler
// of the metrics listener.
func buildMetrics(pool *pgxpool.Pool, backlogs backlogCollector, routes []httpserver.Route, serviceNames []string, log *slog.Logger) (*httpserver.HTTPMetrics, http.Handler, error) {
	registry, err := newMetricsRegistry(pool, backlogs)
	if err != nil {
		return nil, nil, fmt.Errorf("metrics registry: %w", err)
	}
	requestMetrics, err := httpserver.NewHTTPMetrics(registry, routes, serviceNames)
	if err != nil {
		return nil, nil, fmt.Errorf("request metrics: %w", err)
	}
	return requestMetrics, observability.MetricsHandler(registry, log), nil
}

var (
	outboxEventsDesc          = observability.MetricDesc("outbox_events", "Outbox events kept, by state (GLD-028).", "state")
	outboxOldestDesc          = observability.MetricDesc("outbox_oldest_pending_age_seconds", "Age of the oldest pending outbox event (0 when none).")
	outboxConsumerDesc        = observability.MetricDesc("outbox_consumer_failed_events", "Given-up outbox events per consumer that refused them.", "consumer")
	caseExportJobsDesc        = observability.MetricDesc("case_export_jobs", "Case export jobs waiting or being built, by status (GLD-029).", "status")
	backlogScrapeErrDesc      = observability.MetricDesc("backlog_scrape_error", "1 when the last read of a backlog (outbox, case export, notification) failed.", "backlog")
	notificationMailsDesc     = observability.MetricDesc("notification_mails", "Notification mails to send or given up, by state (GLD-102).", "state")
	notificationOldestDueDesc = observability.MetricDesc("notification_mail_oldest_due_age_seconds",
		"How long the oldest mail due has waited (0 when none); growing, no sender runs (GLD-112).")
)

// backlogCollector reads the outbox, case export and notification mail
// backlogs from the database at scrape time; they are shared by every
// replica, so any replica reports them.
type backlogCollector struct {
	core          *core.Service
	exports       *caseexport.Service
	notifications *notification.Service
	log           *slog.Logger
}

// Describe sends the backlog metric descriptions.
func (backlogCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{outboxEventsDesc, outboxOldestDesc, outboxConsumerDesc, caseExportJobsDesc, backlogScrapeErrDesc, notificationMailsDesc, notificationOldestDueDesc} {
		ch <- d
	}
}

// Collect reads the backlogs; a failed read reports backlog_scrape_error=1
// instead of failing the whole scrape.
func (c backlogCollector) Collect(ch chan<- prometheus.Metric) {
	// A Prometheus collector receives no context: the scrape is bounded here.
	ctx, cancel := context.WithTimeout(context.Background(), backlogScrapeTimeout)
	defer cancel()
	ch <- scrapeError("outbox", c.collectOutbox(ctx, ch), c.log)
	ch <- scrapeError("case_export", c.collectExports(ctx, ch), c.log)
	ch <- scrapeError("notification", c.collectNotifications(ctx, ch), c.log)
}

// collectNotifications reports the mail queue (GLD-112): an oldest due age
// that keeps growing means no sender runs (a stopped `goeland-server notify` or cron).
func (c backlogCollector) collectNotifications(ctx context.Context, ch chan<- prometheus.Metric) error {
	b, err := c.notifications.Backlog(ctx)
	if err != nil {
		return err
	}
	ch <- prometheus.MustNewConstMetric(notificationMailsDesc, prometheus.GaugeValue, float64(b.Pending), "pending")
	ch <- prometheus.MustNewConstMetric(notificationMailsDesc, prometheus.GaugeValue, float64(b.Failed), "failed")
	age := 0.0
	if b.OldestDueAt != nil {
		age = time.Since(*b.OldestDueAt).Seconds()
	}
	ch <- prometheus.MustNewConstMetric(notificationOldestDueDesc, prometheus.GaugeValue, age)
	return nil
}

func (c backlogCollector) collectOutbox(ctx context.Context, ch chan<- prometheus.Metric) error {
	status, err := c.core.OutboxStatus(ctx)
	if err != nil {
		return err
	}
	ch <- prometheus.MustNewConstMetric(outboxEventsDesc, prometheus.GaugeValue, float64(status.Pending), "pending")
	ch <- prometheus.MustNewConstMetric(outboxEventsDesc, prometheus.GaugeValue, float64(status.Failed), "failed")
	ch <- prometheus.MustNewConstMetric(outboxEventsDesc, prometheus.GaugeValue, float64(status.Published), "published")
	age := 0.0
	if status.OldestPendingAt != nil {
		age = time.Since(*status.OldestPendingAt).Seconds()
	}
	ch <- prometheus.MustNewConstMetric(outboxOldestDesc, prometheus.GaugeValue, age)
	for _, consumer := range status.Consumers {
		ch <- prometheus.MustNewConstMetric(outboxConsumerDesc, prometheus.GaugeValue, float64(consumer.Failed), consumer.Name)
	}
	return nil
}

func (c backlogCollector) collectExports(ctx context.Context, ch chan<- prometheus.Metric) error {
	queued, running, err := c.exports.QueueCounts(ctx)
	if err != nil {
		return err
	}
	ch <- prometheus.MustNewConstMetric(caseExportJobsDesc, prometheus.GaugeValue, float64(queued), "QUEUED")
	ch <- prometheus.MustNewConstMetric(caseExportJobsDesc, prometheus.GaugeValue, float64(running), "RUNNING")
	return nil
}

// scrapeError reports whether reading a backlog failed, and logs why.
func scrapeError(backlog string, err error, log *slog.Logger) prometheus.Metric {
	value := 0.0
	if err != nil {
		value = 1
		log.Warn("metrics: backlog read failed", "backlog", backlog, "error", err)
	}
	return prometheus.MustNewConstMetric(backlogScrapeErrDesc, prometheus.GaugeValue, value, backlog)
}
