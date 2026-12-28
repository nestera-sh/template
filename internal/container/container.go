package container

import (
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nestera-sh/template/internal/config"
	"github.com/nestera-sh/template/internal/consumer/tripcommands"
	"github.com/nestera-sh/template/internal/gateway/push"
	grpcTrip "github.com/nestera-sh/template/internal/grpc/trip"
	"github.com/nestera-sh/template/internal/infra/kafka"
	"github.com/nestera-sh/template/internal/infra/postgres/transaction"
	"github.com/nestera-sh/template/internal/infra/telemetry"
	"github.com/nestera-sh/template/internal/repository/trip"
	createUC "github.com/nestera-sh/template/internal/usecase/trip/create"
	finishUC "github.com/nestera-sh/template/internal/usecase/trip/finish"
	getUC "github.com/nestera-sh/template/internal/usecase/trip/get"
	getPosUC "github.com/nestera-sh/template/internal/usecase/trip/get_positions"
	savePosUC "github.com/nestera-sh/template/internal/usecase/trip/save_position"
	"github.com/nestera-sh/template/internal/worker/positions"
)

type Container struct {
	CreateTrip   *createUC.UseCase
	GetTrip      *getUC.UseCase
	FinishTrip   *finishUC.UseCase
	SavePosition *savePosUC.UseCase
	GetPositions *getPosUC.UseCase
	Scanner      *positions.Scanner
	GrpcServer   *grpcTrip.Server
	Consumer     *tripcommands.Consumer
	Producer     *kafka.Producer
	PushClient   *push.GRPCClient
	LagMonitor   *kafka.LagMonitor
}

func New(pool *pgxpool.Pool, cfg *config.Config) *Container {
	txManager := transaction.NewManager(pool)
	tripRepo := trip.NewRepository(pool)

	brokers := strings.Split(cfg.BrokerBrokers, ",")
	producer := kafka.NewProducer(brokers, cfg.TripEventsTopic)

	pushClient, _ := push.NewGRPCClient(cfg.PushGRPCAddr, cfg.PushRequestTimeout)

	baseMetrics, _ := telemetry.NewMetrics()
	posMetrics, _ := positions.NewOTelMetrics()

	createUc := createUC.New(tripRepo, txManager, baseMetrics)
	getUc := getUC.New(tripRepo)
	finishUc := finishUC.New(tripRepo, txManager, baseMetrics, producer)
	savePosUc := savePosUC.New(tripRepo, txManager, baseMetrics)
	getPosUc := getPosUC.New(tripRepo)

	scanner := positions.NewScanner(
		tripRepo,
		pushClient,
		posMetrics,
		cfg.PositionCheckInterval,
		cfg.PositionStaleAfter,
		cfg.PositionWorkers,
		cfg.PositionQueueSize,
		cfg.PushRequestTimeout,
	)

	grpcSrv := grpcTrip.New(createUc, getUc, finishUc, savePosUc, getPosUc)

	consumer := tripcommands.NewConsumer(
		brokers,
		cfg.TripCommandsTopic,
		cfg.TripCommandsDLQTopic,
		cfg.ConsumerGroup,
		createUc,
		tripRepo,
		txManager,
		baseMetrics,
	)

	lagMonitor := kafka.NewLagMonitor(
		brokers,
		cfg.ConsumerGroup,
		cfg.TripCommandsTopic,
		baseMetrics,
		10*time.Second,
	)

	return &Container{
		CreateTrip:   createUc,
		GetTrip:      getUc,
		FinishTrip:   finishUc,
		SavePosition: savePosUc,
		GetPositions: getPosUc,
		Scanner:      scanner,
		GrpcServer:   grpcSrv,
		Consumer:     consumer,
		Producer:     producer,
		PushClient:   pushClient,
		LagMonitor:   lagMonitor,
	}
}
