package kafka

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
)

type LagMetrics interface {
	SetConsumerLag(ctx context.Context, lag int64)
}

type LagMonitor struct {
	brokers  []string
	group    string
	topic    string
	metrics  LagMetrics
	interval time.Duration
}

func NewLagMonitor(brokers []string, group, topic string, metrics LagMetrics, interval time.Duration) *LagMonitor {
	return &LagMonitor{
		brokers:  brokers,
		group:    group,
		topic:    topic,
		metrics:  metrics,
		interval: interval,
	}
}

func (m *LagMonitor) Start(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	slog.Info("lag monitor started", "group", m.group, "topic", m.topic, "interval", m.interval)

	for {
		select {
		case <-ctx.Done():
			slog.Info("lag monitor stopped")
			return
		case <-ticker.C:
			lag, err := m.fetchLag(ctx)
			if err != nil {
				slog.Error("failed to fetch lag", "err", err)
				continue
			}
			m.metrics.SetConsumerLag(ctx, lag)
		}
	}
}

func (m *LagMonitor) fetchLag(ctx context.Context) (int64, error) {
	client := &kafka.Client{
		Addr: kafka.TCP(m.brokers...),
	}

	offResp, err := client.OffsetFetch(ctx, &kafka.OffsetFetchRequest{
		GroupID: m.group,
	})
	if err != nil {
		return 0, err
	}

	conn, err := kafka.DialLeader(ctx, "tcp", m.brokers[0], m.topic, 0)
	if err != nil {
		return 0, err
	}

	partitions, err := conn.ReadPartitions(m.topic)
	if err != nil {
		_ = conn.Close()
		return 0, err
	}
	_ = conn.Close()

	var totalLag int64
	for _, p := range partitions {
		high, err := m.fetchLastOffset(ctx, m.brokers[0], m.topic, p.ID)
		if err != nil {
			continue
		}

		var committed int64
		if parts, ok := offResp.Topics[m.topic]; ok {
			for _, op := range parts {
				if p.ID == op.Partition {
					committed = op.CommittedOffset
					break
				}
			}
		}

		if high > committed {
			totalLag += high - committed
		}
	}

	return totalLag, nil
}

func (m *LagMonitor) fetchLastOffset(ctx context.Context, broker, topic string, partition int) (int64, error) {
	conn, err := kafka.DialLeader(ctx, "tcp", broker, topic, partition)
	if err != nil {
		return 0, err
	}
	defer conn.Close()

	return conn.ReadLastOffset()
}

var _ = errors.New
