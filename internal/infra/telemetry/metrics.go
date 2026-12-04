package telemetry

import (
	"context"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Metrics struct {
	tripsCreated   metric.Int64Counter
	tripsCompleted metric.Int64Counter
	tripsActive    metric.Int64UpDownCounter
	positionsSaved metric.Int64Counter

	// Метрики для работы 3
	staleChecks         metric.Int64Counter
	positionRequests    metric.Int64Counter
	positionRequestsDur metric.Float64Histogram
	queueSize           metric.Int64Gauge
	workersActive       metric.Int64Gauge
}

func NewMetrics() (*Metrics, error) {
	meter := otel.Meter("trip-service")

	created, err := meter.Int64Counter("tripgo.trips.created")
	if err != nil {
		return nil, err
	}
	completed, err := meter.Int64Counter("tripgo.trips.completed")
	if err != nil {
		return nil, err
	}
	active, err := meter.Int64UpDownCounter("tripgo.trips.active")
	if err != nil {
		return nil, err
	}
	positionsSaved, err := meter.Int64Counter("tripgo.positions.saved")
	if err != nil {
		return nil, err
	}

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

	return &Metrics{
		tripsCreated:        created,
		tripsCompleted:      completed,
		tripsActive:         active,
		positionsSaved:      positionsSaved,
		staleChecks:         staleChecks,
		positionRequests:    positionRequests,
		positionRequestsDur: positionRequestsDur,
		queueSize:           queueSize,
		workersActive:       workersActive,
	}, nil
}

func (m *Metrics) IncTripsCreated(ctx context.Context) {
	m.tripsCreated.Add(ctx, 1)
	m.tripsActive.Add(ctx, 1)
}

func (m *Metrics) IncTripsCompleted(ctx context.Context) {
	m.tripsCompleted.Add(ctx, 1)
	m.tripsActive.Add(ctx, -1)
}

func (m *Metrics) IncPositionsSaved(ctx context.Context) {
	m.positionsSaved.Add(ctx, 1)
}

func (m *Metrics) IncStaleCheck(ctx context.Context, result string) {
	m.staleChecks.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *Metrics) IncPositionRequest(ctx context.Context, result string) {
	m.positionRequests.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *Metrics) IncPositionRequestDuration(ctx context.Context, result string, duration time.Duration) {
	m.positionRequestsDur.Record(ctx, duration.Seconds(), metric.WithAttributes(attribute.String("result", result)))
}

func (m *Metrics) SetQueueSize(ctx context.Context, size int64) {
	m.queueSize.Record(ctx, size)
}

func (m *Metrics) SetWorkersActive(ctx context.Context, active int64) {
	m.workersActive.Record(ctx, active)
}
