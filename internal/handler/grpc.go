package handler

import (
	"context"
	"errors"
	"net/http"
	"strings"

	pb "github.com/gradis/ya-pr_shorturl/api/shortener"
	"github.com/gradis/ya-pr_shorturl/internal/auth"
	"github.com/gradis/ya-pr_shorturl/internal/service"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type rpcHandler struct {
	pb.UnimplementedShortenerServiceServer
	svc URLService
}

// WithGRPC shares the HTTP listener and URL service with gRPC.
func WithGRPC(router http.Handler, svc URLService, secret string) http.Handler {
	server := grpc.NewServer(grpc.UnaryInterceptor(authenticateRPC([]byte(secret))))
	pb.RegisterShortenerServiceServer(server, &rpcHandler{svc: svc})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor == 2 && strings.HasPrefix(r.Header.Get("Content-Type"), "application/grpc") {
			server.ServeHTTP(w, r)
			return
		}
		router.ServeHTTP(w, r)
	})
}

func authenticateRPC(key []byte) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		tokens := metadata.ValueFromIncomingContext(ctx, "authorization")
		var id string
		if len(tokens) == 0 {
			user, err := auth.NewUserID()
			if err != nil {
				return nil, status.Error(codes.Internal, "cannot create identity")
			}
			token, err := auth.Sign(user, key)
			if err != nil {
				return nil, status.Error(codes.Internal, "cannot sign identity")
			}
			if err := grpc.SetHeader(ctx, metadata.Pairs("authorization", token)); err != nil {
				return nil, status.Error(codes.Internal, "cannot send token")
			}
			id = user
		} else {
			user, err := auth.Verify(strings.TrimPrefix(tokens[0], "Bearer "), key)
			if len(tokens) != 1 || err != nil {
				return nil, status.Error(codes.Unauthenticated, "invalid token")
			}
			id = user
		}
		return next(auth.WithUserID(ctx, id), req)
	}
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, service.ErrInvalidURL):
		return status.Error(codes.InvalidArgument, "invalid URL")
	case errors.Is(err, service.ErrURLNotFound), errors.Is(err, service.ErrURLDeleted):
		return status.Error(codes.NotFound, "URL unavailable")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return status.Error(codes.Internal, "storage error")
	}
}
func (h *rpcHandler) ShortenURL(ctx context.Context, req *pb.URLShortenRequest) (*pb.URLShortenResponse, error) {
	url, err := h.svc.AddURL(ctx, req.GetUrl())
	if err != nil && !errors.Is(err, service.ErrURLAlreadyExists) {
		return nil, rpcError(err)
	}
	return &pb.URLShortenResponse{Result: url}, nil
}
func (h *rpcHandler) ExpandURL(ctx context.Context, req *pb.URLExpandRequest) (*pb.URLExpandResponse, error) {
	url, err := h.svc.GetURLByID(ctx, req.GetId())
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.URLExpandResponse{Result: url}, nil
}
func (h *rpcHandler) ListUserURLs(ctx context.Context, _ *emptypb.Empty) (*pb.UserURLsResponse, error) {
	urls, err := h.svc.GetUserURLs(ctx)
	if err != nil {
		return nil, rpcError(err)
	}
	result := &pb.UserURLsResponse{}
	for _, url := range urls {
		result.Url = append(result.Url, &pb.URLData{ShortUrl: url.ShortURL, OriginalUrl: url.OriginalURL})
	}
	return result, nil
}
