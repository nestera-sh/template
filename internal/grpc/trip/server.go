package trip

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	domainTrip "github.com/nestera-sh/template/internal/domain/trip"
	pb "github.com/nestera-sh/template/internal/generated/trip/v1"
	"github.com/nestera-sh/template/internal/model"
	createUC "github.com/nestera-sh/template/internal/usecase/trip/create"
	finishUC "github.com/nestera-sh/template/internal/usecase/trip/finish"
	getUC "github.com/nestera-sh/template/internal/usecase/trip/get"
	getPosUC "github.com/nestera-sh/template/internal/usecase/trip/get_positions"
	savePosUC "github.com/nestera-sh/template/internal/usecase/trip/save_position"
)

type Server struct {
	pb.UnimplementedTripServiceServer
	createUC  *createUC.UseCase
	getUC     *getUC.UseCase
	finishUC  *finishUC.UseCase
	savePosUC *savePosUC.UseCase
	getPosUC  *getPosUC.UseCase
}

func New(
	createUC *createUC.UseCase,
	getUC *getUC.UseCase,
	finishUC *finishUC.UseCase,
	savePosUC *savePosUC.UseCase,
	getPosUC *getPosUC.UseCase,
) *Server {
	return &Server{
		createUC:  createUC,
		getUC:     getUC,
		finishUC:  finishUC,
		savePosUC: savePosUC,
		getPosUC:  getPosUC,
	}
}

func (s *Server) CreateTrip(ctx context.Context, req *pb.CreateTripRequest) (*pb.Trip, error) {
	userID, err := uuid.Parse(req.UserId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid user_id")
	}
	driverID, err := uuid.Parse(req.DriverId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid driver_id")
	}

	t, err := s.createUC.Execute(ctx, createUC.CreateTripInput{
		UserID:         userID,
		DriverID:       driverID,
		StartLatitude:  req.StartPoint.Latitude,
		StartLongitude: req.StartPoint.Longitude,
		EndLatitude:    req.EndPoint.Latitude,
		EndLongitude:   req.EndPoint.Longitude,
		Price:          req.Price,
	})
	if err != nil {
		return nil, mapError(err)
	}

	return toProtoTrip(t), nil
}

func (s *Server) GetTrip(ctx context.Context, req *pb.GetTripRequest) (*pb.Trip, error) {
	t, err := s.getUC.Execute(ctx, req.TripId)
	if err != nil {
		return nil, mapError(err)
	}
	return toProtoTrip(t), nil
}

func (s *Server) FinishTrip(ctx context.Context, req *pb.FinishTripRequest) (*pb.Trip, error) {
	t, err := s.finishUC.Execute(ctx, req.TripId)
	if err != nil {
		return nil, mapError(err)
	}
	return toProtoTrip(t), nil
}

func (s *Server) AddPosition(ctx context.Context, req *pb.AddPositionRequest) (*pb.Position, error) {
	tripID, err := uuid.Parse(req.TripId)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid trip_id")
	}

	p, err := s.savePosUC.Execute(ctx, savePosUC.Input{
		TripID:     tripID,
		Latitude:   req.Coordinates.Latitude,
		Longitude:  req.Coordinates.Longitude,
		RecordedAt: req.RecordedAt.AsTime(),
	})
	if err != nil {
		return nil, mapError(err)
	}

	return toProtoPosition(p), nil
}

func (s *Server) ListPositions(ctx context.Context, req *pb.ListPositionsRequest) (*pb.ListPositionsResponse, error) {
	positions, err := s.getPosUC.Execute(ctx, req.TripId)
	if err != nil {
		return nil, mapError(err)
	}

	resp := &pb.ListPositionsResponse{
		Positions: make([]*pb.Position, 0, len(positions)),
	}
	for _, p := range positions {
		resp.Positions = append(resp.Positions, toProtoPosition(&p))
	}
	return resp, nil
}

func mapError(err error) error {
	switch {
	case errors.Is(err, domainTrip.ErrTripNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, domainTrip.ErrTripCompleted):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, domainTrip.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, err.Error())
	default:
		return status.Error(codes.Internal, "internal error")
	}
}

func toProtoTrip(t *model.Trip) *pb.Trip {
	res := &pb.Trip{
		Id:         t.ID.String(),
		UserId:     t.UserID.String(),
		DriverId:   t.DriverID.String(),
		StartPoint: &pb.Coordinates{Latitude: t.StartLatitude, Longitude: t.StartLongitude},
		EndPoint:   &pb.Coordinates{Latitude: t.EndLatitude, Longitude: t.EndLongitude},
		Price:      t.Price,
		StartedAt:  timestamppb.New(t.StartedAt),
	}

	if t.Status == model.TripStatusCompleted {
		res.Status = pb.TripStatus_TRIP_STATUS_COMPLETED
	} else {
		res.Status = pb.TripStatus_TRIP_STATUS_ACTIVE
	}

	if t.FinishedAt != nil {
		res.FinishedAt = timestamppb.New(*t.FinishedAt)
	}
	if t.LastPositionAt != nil {
		res.LastPositionAt = timestamppb.New(*t.LastPositionAt)
	}
	return res
}

func toProtoPosition(p *model.Position) *pb.Position {
	return &pb.Position{
		Id:          p.ID,
		TripId:      p.TripID.String(),
		Coordinates: &pb.Coordinates{Latitude: p.Coordinates.Latitude, Longitude: p.Coordinates.Longitude},
		RecordedAt:  timestamppb.New(p.RecordedAt),
	}
}
