package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/nestera-sh/template/internal/config"
	"github.com/nestera-sh/template/internal/container"
	api "github.com/nestera-sh/template/internal/generated"
	pb "github.com/nestera-sh/template/internal/generated/trip/v1"
	grpcMiddleware "github.com/nestera-sh/template/internal/grpc/middleware"
	httpHealth "github.com/nestera-sh/template/internal/http"
	appMiddleware "github.com/nestera-sh/template/internal/http/middleware"
	createHandler "github.com/nestera-sh/template/internal/http/trip/create"
	finishHandler "github.com/nestera-sh/template/internal/http/trip/finish"
	getHandler "github.com/nestera-sh/template/internal/http/trip/get"
	getPosHandler "github.com/nestera-sh/template/internal/http/trip/get_positions"
	savePosHandler "github.com/nestera-sh/template/internal/http/trip/save_position"
	"github.com/nestera-sh/template/internal/infra/postgres"
	"github.com/nestera-sh/template/internal/infra/telemetry"
)

func main() {
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "err", err)
		os.Exit(1)
	}

	shutdownTelemetry, err := telemetry.Init(context.Background(), cfg.LogLevel)
	if err != nil {
		slog.Error("init telemetry", "err", err)
		os.Exit(1)
	}
	defer func() { _ = shutdownTelemetry(context.Background()) }()

	pool, err := postgres.New(context.Background(), cfg.DatabaseURL, cfg.DatabaseMaxConns, cfg.DatabaseMinConns, cfg.DatabaseConnectTimeout, cfg.DatabaseMaxConnLifetime)
	if err != nil {
		slog.Error("connect to db", "err", err)
		return
	}
	defer pool.Close()

	cnt := container.New(pool, cfg)
	defer cnt.Producer.Close()
	defer cnt.PushClient.Close()

	createH := createHandler.New(cnt.CreateTrip)
	getH := getHandler.New(cnt.GetTrip)
	finishH := finishHandler.New(cnt.FinishTrip)
	savePosH := savePosHandler.New(cnt.SavePosition, cnt.Scanner.CancelTask)
	getPosH := getPosHandler.New(cnt.GetPositions)

	mux := chi.NewRouter()
	mux.Use(appMiddleware.Recover)
	mux.Use(appMiddleware.Tracing)
	mux.Use(appMiddleware.Logging)

	mux.Get("/health", httpHealth.Health)
	mux.Get("/ready", func(w http.ResponseWriter, r *http.Request) { httpHealth.Ready(w, r, pool) })

	api.HandlerWithOptions(&tripServer{createH: createH, getH: getH, finishH: finishH, pool: pool}, api.ChiServerOptions{
		BaseRouter: mux,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(api.Problem{
				Type: "https://tripgo.example/problems/invalid-request", Title: "Invalid request",
				Status: http.StatusBadRequest, Code: "invalid_request", Detail: strPtr(err.Error()), Instance: strPtr(r.URL.Path),
			})
		},
	})

	mux.Post("/api/v1/trips/{tripId}/positions", func(w http.ResponseWriter, r *http.Request) { savePosH.ServeHTTP(w, r, chi.URLParam(r, "tripId")) })
	mux.Get("/api/v1/trips/{tripId}/positions", func(w http.ResponseWriter, r *http.Request) { getPosH.ServeHTTP(w, r, chi.URLParam(r, "tripId")) })

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: mux, ReadTimeout: 5 * time.Second, ReadHeaderTimeout: 2 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}

	go func() {
		slog.Info("starting HTTP server", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("HTTP server failed", "err", err)
		}
	}()

	grpcSrv := grpc.NewServer(grpc.ChainUnaryInterceptor(grpcMiddleware.RecoverInterceptor, grpcMiddleware.LoggingInterceptor))
	pb.RegisterTripServiceServer(grpcSrv, cnt.GrpcServer)
	reflection.Register(grpcSrv)

	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(grpcSrv, healthSrv)

	go func() {
		lis, err := net.Listen("tcp", cfg.GRPCAddr)
		if err != nil {
			slog.Error("failed to listen gRPC", "err", err)
			return
		}
		slog.Info("starting gRPC server", "addr", cfg.GRPCAddr)
		if err := grpcSrv.Serve(lis); err != nil {
			slog.Error("gRPC server failed", "err", err)
		}
	}()

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	scannerCtx, stopScanner := context.WithCancel(context.Background())
	defer stopScanner()
	scannerDone := make(chan struct{})
	go func() {
		defer close(scannerDone)
		cnt.Scanner.Start(scannerCtx, cfg.ShutdownTimeout)
	}()

	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	defer stopConsumer()
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		cnt.Consumer.Start(consumerCtx)
	}()

	lagCtx, stopLagMonitor := context.WithCancel(context.Background())
	defer stopLagMonitor()
	lagDone := make(chan struct{})
	go func() {
		defer close(lagDone)
		cnt.LagMonitor.Start(lagCtx)
	}()

	<-sigCtx.Done()
	slog.Info("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("http shutdown failed", "err", err)
	}
	slog.Info("http server stopped")

	grpcSrv.GracefulStop()
	slog.Info("gRPC server stopped")

	stopScanner()
	<-scannerDone
	slog.Info("scanner stopped")

	stopConsumer()
	<-consumerDone
	_ = cnt.Consumer.Close()
	slog.Info("consumer stopped")

	stopLagMonitor()
	<-lagDone
	slog.Info("lag monitor stopped")

	slog.Info("server stopped")
}

func strPtr(s string) *string { return &s }

type tripServer struct {
	api.Unimplemented
	createH *createHandler.Handler
	getH    *getHandler.Handler
	finishH *finishHandler.Handler
	pool    interface{ Ping(context.Context) error }
}

func (s *tripServer) Health(w http.ResponseWriter, r *http.Request) { httpHealth.Health(w, r) }
func (s *tripServer) Ready(w http.ResponseWriter, r *http.Request)  { httpHealth.Ready(w, r, s.pool) }

func (s *tripServer) CreateTrip(w http.ResponseWriter, r *http.Request, _ api.CreateTripParams) {
	s.createH.ServeHTTP(w, r)
}

func (s *tripServer) GetTrip(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	s.getH.ServeHTTP(w, r, tripID.String())
}

func (s *tripServer) FinishTrip(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	s.finishH.ServeHTTP(w, r, tripID.String())
}
