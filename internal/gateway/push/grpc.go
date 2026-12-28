package push

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pb "github.com/nestera-sh/template/internal/generated/push/v1"
)

type GRPCClient struct {
	conn    *grpc.ClientConn
	client  pb.PushServiceClient
	timeout time.Duration
}

func NewGRPCClient(addr string, timeout time.Duration) (*GRPCClient, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("connect to push grpc: %w", err)
	}
	return &GRPCClient{
		conn:    conn,
		client:  pb.NewPushServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (c *GRPCClient) Close() error {
	return c.conn.Close()
}

func (c *GRPCClient) RequestPosition(ctx context.Context, tripID, driverID string) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req := &pb.SendPushRequest{
		RequestId:   tripID,
		RecipientId: driverID,
		Kind:        pb.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID},
	}

	_, err := c.client.SendPush(ctx, req)
	if err != nil {
		st, ok := status.FromError(err)
		if ok {
			switch st.Code() {
			case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
				return fmt.Errorf("push grpc (retryable): %w", err)
			}
		}
		return fmt.Errorf("push grpc: %w", err)
	}
	return nil
}
