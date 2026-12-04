package positions

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type OTelMetrics struct {
	staleChecks         metric.Int64Counter
	positionRequests    metric.Int64Counter
	positionRequestsDur metric.Float64Histogram
	queueSize           metric.Int64Gauge
	workersActive       metric.Int64Gauge
}

func NewOTelMetrics() (*OTelMetrics, error) {
	meter := otel.Meter("trip-service")

	staleChecks, err := meter.Int64Counter("tripgo.stale_checks")
	if err != nil {
		return nil, err
	}
	positionRequests, err := meter.Int64Counter("tripgo.position_requests")
	if err != nil {
		return nil, err
	}
	positionRequestsDur, err := meter.Float64Histogram("tripgo.position_requests.duration")
	if err != nil {
		return nil, err
	}
	queueSize, err := meter.Int64Gauge("tripgo.position_requests.queue.size")
	if err != nil {
		return nil, err
	}
	workersActive, err := meter.Int64Gauge("tripgo.position_requests.workers.active")
	if err != nil {
		return nil, err
	}

	return &OTelMetrics{
		staleChecks:         staleChecks,
		positionRequests:    positionRequests,
		positionRequestsDur: positionRequestsDur,
		queueSize:           queueSize,
		workersActive:       workersActive,
	}, nil
}

func (m *OTelMetrics) IncStaleCheck(ctx context.Context, result string) {
	m.staleChecks.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *OTelMetrics) IncPositionRequest(ctx context.Context, result string) {
	m.positionRequests.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *OTelMetrics) IncPositionRequestDuration(ctx context.Context, result string, duration time.Duration) {
	m.positionRequestsDur.Record(ctx, duration.Seconds(), metric.WithAttributes(attribute.String("result", result)))
}

func (m *OTelMetrics) SetQueueSize(ctx context.Context, size int64) {
	m.queueSize.Record(ctx, size)
}

func (m *OTelMetrics) SetWorkersActive(ctx context.Context, active int64) {
	m.workersActive.Record(ctx, active)
}
