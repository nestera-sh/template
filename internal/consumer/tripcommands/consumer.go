package tripcommands

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/segmentio/kafka-go"

	"github.com/nestera-sh/template/internal/model"
	createUC "github.com/nestera-sh/template/internal/usecase/trip/create"
)

//go:generate go run go.uber.org/mock/mockgen -source=consumer.go -destination=mocks_test.go -package=tripcommands_test

type tripRepo interface {
	SaveCommand(ctx context.Context, commandID uuid.UUID, tripID string) (bool, error)
}

type txManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type Metrics interface {
	IncCommandsConsumed(ctx context.Context, result string)
}

type createUseCase interface {
	Execute(ctx context.Context, input createUC.CreateTripInput) (*model.Trip, error)
}

type Consumer struct {
	reader        *kafka.Reader
	dlqWriter     *kafka.Writer
	createUseCase createUseCase
	repo          tripRepo
	txMgr         txManager
	metrics       Metrics

	partitionChans map[int]chan kafka.Message
	mu             sync.Mutex
	wg             sync.WaitGroup
}

func NewConsumer(
	brokers []string,
	topic, dlqTopic, group string,
	uc createUseCase,
	repo tripRepo,
	txMgr txManager,
	metrics Metrics,
) *Consumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:  brokers,
		Topic:    topic,
		GroupID:  group,
		MinBytes: 10,
		MaxBytes: 10e6,
	})
	dlqWriter := &kafka.Writer{
		Addr:     kafka.TCP(brokers...),
		Topic:    dlqTopic,
		Balancer: &kafka.LeastBytes{},
	}
	return &Consumer{
		reader:         reader,
		dlqWriter:      dlqWriter,
		createUseCase:  uc,
		repo:           repo,
		txMgr:          txMgr,
		metrics:        metrics,
		partitionChans: make(map[int]chan kafka.Message),
	}
}

type CreateTripCommand struct {
	CommandID  uuid.UUID `json:"command_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	StartPoint struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"start_point"`
	EndPoint struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"end_point"`
	Price int64 `json:"price"`
}

func (c *Consumer) Start(ctx context.Context) {
	slog.Info("consumer started")

	go c.dispatch(ctx)

	<-ctx.Done()
	slog.Info("consumer stopping...")

	c.mu.Lock()
	for _, ch := range c.partitionChans {
		close(ch)
	}
	c.mu.Unlock()

	c.wg.Wait()
	_ = c.reader.Close()
	_ = c.dlqWriter.Close()
	slog.Info("consumer stopped")
}

func (c *Consumer) dispatch(ctx context.Context) {
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("failed to fetch message", "err", err)
			continue
		}
		c.sendToPartition(msg)
	}
}

func (c *Consumer) sendToPartition(msg kafka.Message) {
	c.mu.Lock()
	ch, ok := c.partitionChans[msg.Partition]
	if !ok {
		ch = make(chan kafka.Message, 16)
		c.partitionChans[msg.Partition] = ch
		c.wg.Add(1)
		go func(part int, ch chan kafka.Message) {
			defer c.wg.Done()
			c.workerPartition(part, ch)
		}(msg.Partition, ch)
	}
	c.mu.Unlock()

	ch <- msg
}

func (c *Consumer) workerPartition(partition int, ch chan kafka.Message) {
	slog.Info("partition worker started", "partition", partition)
	for msg := range ch {
		if err := c.ProcessMessage(context.Background(), msg.Value); err != nil {
			slog.Error("failed to handle message, sending to DLQ",
				"err", err, "partition", partition, "offset", msg.Offset)
			c.SendToDLQ(context.Background(), msg, err)
		}

		if err := c.reader.CommitMessages(context.Background(), msg); err != nil {
			slog.Error("failed to commit message", "err", err, "partition", partition, "offset", msg.Offset)
		}
	}
	slog.Info("partition worker stopped", "partition", partition)
}

func (c *Consumer) ProcessMessage(ctx context.Context, body []byte) error {
	var cmd CreateTripCommand
	if err := json.Unmarshal(body, &cmd); err != nil {
		return fmt.Errorf("unmarshal command: %w", err)
	}

	if cmd.CommandID == uuid.Nil {
		return fmt.Errorf("missing command_id")
	}

	var newTripID string

	err := c.txMgr.Do(ctx, func(ctx context.Context) error {
		isNew, err := c.repo.SaveCommand(ctx, cmd.CommandID, cmd.CommandID.String())
		if err != nil {
			return err
		}
		if !isNew {
			slog.Info("duplicate command", "command_id", cmd.CommandID)
			if c.metrics != nil {
				c.metrics.IncCommandsConsumed(ctx, "duplicate")
			}
			return nil
		}

		t, err := c.createUseCase.Execute(ctx, createUC.CreateTripInput{
			UserID:         cmd.UserID,
			DriverID:       cmd.DriverID,
			StartLatitude:  cmd.StartPoint.Latitude,
			StartLongitude: cmd.StartPoint.Longitude,
			EndLatitude:    cmd.EndPoint.Latitude,
			EndLongitude:   cmd.EndPoint.Longitude,
			Price:          cmd.Price,
		})
		if err != nil {
			return err
		}
		newTripID = t.ID.String()
		return nil
	})
	if err != nil {
		if c.metrics != nil {
			c.metrics.IncCommandsConsumed(ctx, "dlq")
		}
		return err
	}

	if newTripID != "" && c.metrics != nil {
		c.metrics.IncCommandsConsumed(ctx, "ok")
	}
	return nil
}

func (c *Consumer) SendToDLQ(ctx context.Context, msg kafka.Message, err error) {
	headers := make([]kafka.Header, 0, len(msg.Headers)+6)
	headers = append(headers, msg.Headers...)

	headers = append(headers,
		kafka.Header{Key: "dlq.reason", Value: []byte("handle_error")},
		kafka.Header{Key: "dlq.error", Value: []byte(err.Error())},
		kafka.Header{Key: "dlq.original_topic", Value: []byte(msg.Topic)},
		kafka.Header{Key: "dlq.original_partition", Value: fmt.Appendf(nil, "%d", msg.Partition)},
		kafka.Header{Key: "dlq.original_offset", Value: fmt.Appendf(nil, "%d", msg.Offset)},
		kafka.Header{Key: "dlq.occurred_at", Value: []byte(time.Now().UTC().Format(time.RFC3339))},
	)
	dlqMsg := kafka.Message{Key: msg.Key, Value: msg.Value, Headers: headers}
	if writeErr := c.dlqWriter.WriteMessages(ctx, dlqMsg); writeErr != nil {
		slog.Error("failed to write to DLQ", "err", writeErr)
	}
}

func (c *Consumer) Close() error {
	return nil
}
