package telemetry

import (
	"context"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type Metrics struct {
	tripsCreated   metric.Int64Counter
	tripsCompleted metric.Int64Counter
	tripsActive    metric.Int64UpDownCounter
	positionsSaved metric.Int64Counter

	eventsPublished  metric.Int64Counter
	commandsConsumed metric.Int64Counter
	consumerLag      metric.Int64Gauge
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

	eventsPublished, err := meter.Int64Counter("tripgo.events.published")
	if err != nil {
		return nil, err
	}
	commandsConsumed, err := meter.Int64Counter("tripgo.commands.consumed")
	if err != nil {
		return nil, err
	}
	consumerLag, err := meter.Int64Gauge("tripgo.consumer.lag")
	if err != nil {
		return nil, err
	}

	return &Metrics{
		tripsCreated:     created,
		tripsCompleted:   completed,
		tripsActive:      active,
		positionsSaved:   positionsSaved,
		eventsPublished:  eventsPublished,
		commandsConsumed: commandsConsumed,
		consumerLag:      consumerLag,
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

func (m *Metrics) IncEventsPublished(ctx context.Context, eventType, result string) {
	m.eventsPublished.Add(ctx, 1, metric.WithAttributes(
		attribute.String("event_type", eventType),
		attribute.String("result", result),
	))
}

func (m *Metrics) IncCommandsConsumed(ctx context.Context, result string) {
	m.commandsConsumed.Add(ctx, 1, metric.WithAttributes(
		attribute.String("result", result),
	))
}

func (m *Metrics) SetConsumerLag(ctx context.Context, lag int64) {
	m.consumerLag.Record(ctx, lag)
}
