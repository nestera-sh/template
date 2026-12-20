package tripcommands_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/nestera-sh/template/internal/consumer/tripcommands"
	"github.com/nestera-sh/template/internal/model"
)

const testBroker = "localhost:9092"

func TestConsumer_ProcessMessage_Idempotency(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := NewMocktripRepo(ctrl)
	mockUC := NewMockcreateUseCase(ctrl)
	mockTx := NewMocktxManager(ctrl)
	mockMetrics := NewMockMetrics(ctrl)

	cmd := tripcommands.CreateTripCommand{
		CommandID: uuid.New(),
		UserID:    uuid.New(),
		DriverID:  uuid.New(),
		Price:     1000,
	}
	body, _ := json.Marshal(cmd)

	mockTx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		},
	).Times(1)

	mockRepo.EXPECT().SaveCommand(gomock.Any(), cmd.CommandID, gomock.Any()).Return(false, nil).Times(1)
	mockMetrics.EXPECT().IncCommandsConsumed(gomock.Any(), "duplicate").Times(1)

	consumer := tripcommands.NewConsumer(
		[]string{testBroker}, "topic", "dlq", "group",
		mockUC, mockRepo, mockTx, mockMetrics,
	)

	err := consumer.ProcessMessage(context.Background(), body)
	require.NoError(t, err)
}

func TestConsumer_ProcessMessage_CreatesTrip(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockRepo := NewMocktripRepo(ctrl)
	mockUC := NewMockcreateUseCase(ctrl)
	mockTx := NewMocktxManager(ctrl)
	mockMetrics := NewMockMetrics(ctrl)

	cmd := tripcommands.CreateTripCommand{
		CommandID: uuid.New(),
		UserID:    uuid.New(),
		DriverID:  uuid.New(),
		Price:     1000,
	}
	body, _ := json.Marshal(cmd)

	mockTx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	).Times(1)

	mockRepo.EXPECT().SaveCommand(gomock.Any(), cmd.CommandID, gomock.Any()).Return(true, nil).Times(1)
	mockUC.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(&model.Trip{ID: uuid.New()}, nil).Times(1)
	mockMetrics.EXPECT().IncCommandsConsumed(gomock.Any(), "ok").Times(1)

	consumer := tripcommands.NewConsumer(
		[]string{testBroker}, "topic", "dlq", "group",
		mockUC, mockRepo, mockTx, mockMetrics,
	)

	err := consumer.ProcessMessage(context.Background(), body)
	require.NoError(t, err)
}

func TestConsumer_ProcessMessage_BrokenCommand(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	consumer := tripcommands.NewConsumer(
		[]string{testBroker}, "topic", "dlq", "group",
		nil, nil, nil, nil,
	)

	err := consumer.ProcessMessage(context.Background(), []byte("not a json"))
	require.Error(t, err)
}
