package server

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"time"
	"unicode/utf8"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	grpcmetadata "google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/SSinghNet/music-metadata/internal/httpx"
	"github.com/SSinghNet/music-metadata/internal/metadata"
)

const (
	defaultDeadline    = 30 * time.Second
	priorityKey        = "music-priority"
	backgroundPriority = "background"
	maxRequestBytes    = 64 << 10
)

type Service interface {
	Search(context.Context, *pb.SearchRequest) (*pb.SearchResponse, error)
	GetArtist(ctx context.Context, id string) (*pb.Artist, error)
	GetLabel(ctx context.Context, id string) (*pb.LabelDetails, error)
	GetRelease(ctx context.Context, id, editionID string) (*pb.Release, error)
	ListEditions(ctx context.Context, releaseID string) ([]*pb.EditionSummary, error)
	GetTrack(ctx context.Context, id string) (*pb.Recording, error)
	ListArtistReleases(context.Context, *pb.ListArtistReleasesRequest) (*pb.ListArtistReleasesResponse, error)
	MatchRelease(context.Context, *pb.MatchReleaseRequest) (*pb.MatchReleaseResponse, error)
}

type handler struct {
	pb.UnimplementedMetadataServiceServer
	service Service
}

func NewGRPC(service Service) *grpc.Server {
	srv := grpc.NewServer(grpc.UnaryInterceptor(intercept), grpc.MaxRecvMsgSize(maxRequestBytes))
	pb.RegisterMetadataServiceServer(srv, &handler{service: service})
	grpc_health_v1.RegisterHealthServer(srv, health.NewServer())
	reflection.Register(srv)
	return srv
}

func NewGateway(ctx context.Context, conn *grpc.ClientConn) (http.Handler, error) {
	mux := runtime.NewServeMux(
		runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
			MarshalOptions:   protojson.MarshalOptions{UseProtoNames: true, EmitDefaultValues: true},
			UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: true},
		}),
		runtime.WithMiddlewares(rejectInvalidUTF8),
		runtime.WithHealthzEndpoint(grpc_health_v1.NewHealthClient(conn)),
	)
	return http.MaxBytesHandler(mux, maxRequestBytes), pb.RegisterMetadataServiceHandler(ctx, mux, conn)
}

func rejectInvalidUTF8(next runtime.HandlerFunc) runtime.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request, params map[string]string) {
		query, err := url.QueryUnescape(r.URL.RawQuery)
		if err == nil && utf8.ValidString(query) && utf8.ValidString(r.URL.Path) && isValidForm(r.PostForm) {
			next(w, r, params)
			return
		}
		mux := runtime.NewServeMux()
		_, marshaler := runtime.MarshalerForRequest(mux, r)
		runtime.HTTPError(r.Context(), mux, marshaler, w, r, status.Error(codes.InvalidArgument, "the URL and form must be valid UTF-8 with valid percent-encoding"))
	}
}

func isValidForm(form url.Values) bool {
	for _, values := range form {
		if slices.ContainsFunc(values, func(v string) bool { return !utf8.ValidString(v) }) {
			return false
		}
	}
	return true
}

func (h *handler) Search(ctx context.Context, req *pb.SearchRequest) (*pb.SearchResponse, error) {
	return h.service.Search(ctx, req)
}

func (h *handler) GetArtist(ctx context.Context, req *pb.GetArtistRequest) (*pb.GetArtistResponse, error) {
	artist, err := h.service.GetArtist(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.GetArtistResponse{Artist: artist}, nil
}

func (h *handler) GetLabel(ctx context.Context, req *pb.GetLabelRequest) (*pb.GetLabelResponse, error) {
	label, err := h.service.GetLabel(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.GetLabelResponse{Label: label}, nil
}

func (h *handler) GetRelease(ctx context.Context, req *pb.GetReleaseRequest) (*pb.GetReleaseResponse, error) {
	release, err := h.service.GetRelease(ctx, req.GetId(), req.GetEditionId())
	if err != nil {
		return nil, err
	}
	return &pb.GetReleaseResponse{Release: release}, nil
}

func (h *handler) ListEditions(ctx context.Context, req *pb.ListEditionsRequest) (*pb.ListEditionsResponse, error) {
	editions, err := h.service.ListEditions(ctx, req.GetReleaseId())
	if err != nil {
		return nil, err
	}
	return &pb.ListEditionsResponse{Editions: editions}, nil
}

func (h *handler) GetTrack(ctx context.Context, req *pb.GetTrackRequest) (*pb.GetTrackResponse, error) {
	recording, err := h.service.GetTrack(ctx, req.GetId())
	if err != nil {
		return nil, err
	}
	return &pb.GetTrackResponse{Recording: recording}, nil
}

func (h *handler) ListArtistReleases(ctx context.Context, req *pb.ListArtistReleasesRequest) (*pb.ListArtistReleasesResponse, error) {
	return h.service.ListArtistReleases(ctx, req)
}

func (h *handler) MatchRelease(ctx context.Context, req *pb.MatchReleaseRequest) (*pb.MatchReleaseResponse, error) {
	return h.service.MatchRelease(ctx, req)
}

func intercept(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultDeadline)
		defer cancel()
	}
	if slices.Contains(grpcmetadata.ValueFromIncomingContext(ctx, priorityKey), backgroundPriority) {
		ctx = httpx.WithBackground(ctx)
	}
	var resp any
	err := metadata.Guard(func() (err error) {
		resp, err = next(ctx, req)
		return err
	})()
	if err != nil {
		return nil, toStatus(info.FullMethod, err)
	}
	return resp, nil
}

func toStatus(method string, err error) error {
	if _, ok := status.FromError(err); ok {
		return err
	}
	switch {
	case errors.Is(err, metadata.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, httpx.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "deadline exceeded")
	case httpx.IsRejected(err):
		log.Printf("%s: %v", method, err)
		return status.Error(codes.Internal, "metadata source rejected the lookup")
	default:
		log.Printf("%s: %v", method, err)
		return status.Error(codes.Unavailable, "metadata source is unavailable")
	}
}
