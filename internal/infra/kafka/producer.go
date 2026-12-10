package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"
)

type Producer struct {
	writer *kafka.Writer
}

func NewProducer(brokers []string, topic string) *Producer {
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireAll,
	}
	return &Producer{writer: w}
}

func (p *Producer) Close() error {
	return p.writer.Close()
}

type TripCompletedEvent struct {
	EventID     string    `json:"event_id"`
	TripID      string    `json:"trip_id"`
	CompletedAt time.Time `json:"completed_at"`
}

func (p *Producer) PublishTripCompleted(ctx context.Context, tripID string) error {
	event := TripCompletedEvent{
		EventID:     uuid.New().String(),
		TripID:      tripID,
		CompletedAt: time.Now().UTC(),
	}

	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	err = p.writer.WriteMessages(ctx, kafka.Message{
		Key:   []byte(tripID),
		Value: body,
		Headers: []kafka.Header{
			{Key: "event_type", Value: []byte("trip.completed")},
			{Key: "event_id", Value: []byte(event.EventID)},
			{Key: "content-type", Value: []byte("application/json")},
		},
	})
	if err != nil {
		slog.Error("failed to publish event", "trip_id", tripID, "err", err)
		return fmt.Errorf("publish event: %w", err)
	}

	return nil
}
