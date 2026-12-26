package shortener_test

import (
	"context"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "github.com/gradis/ya-pr_shorturl/api/shortener"
	"github.com/gradis/ya-pr_shorturl/internal/handler"
	"github.com/gradis/ya-pr_shorturl/internal/repository"
	"github.com/gradis/ya-pr_shorturl/internal/service"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestWireRoundTrip(t *testing.T) {
	for _, msg := range []proto.Message{
		&pb.URLShortenRequest{Url: "https://example.org"},
		&pb.URLShortenResponse{Result: "http://s/a"},
		&pb.URLExpandRequest{Id: "a"},
		&pb.URLExpandResponse{Result: "https://example.org"},
		&pb.URLData{ShortUrl: "a", OriginalUrl: "b"},
		&pb.UserURLsResponse{Url: []*pb.URLData{{ShortUrl: "a", OriginalUrl: "b"}}},
	} {
		data, err := proto.Marshal(msg)
		if err != nil {
			t.Fatal(err)
		}
		decoded := msg.ProtoReflect().New().Interface()
		if err := proto.Unmarshal(data, decoded); err != nil || !proto.Equal(msg, decoded) {
			t.Fatalf("round trip: %v %v", decoded, err)
		}
		proto.Reset(decoded)
		if proto.Size(decoded) != 0 {
			t.Fatalf("remaining fields: %v", decoded)
		}
	}
}

func TestTLSClient(t *testing.T) {
	svc := service.NewURLService(repository.NewMemoryRepository(), "https://short", zap.NewNop())
	defer svc.Close()
	srv := httptest.NewUnstartedServer(handler.WithGRPC(http.NotFoundHandler(), svc, "test"))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	conn, err := grpc.NewClient(srv.Listener.Addr().String(), grpc.WithTransportCredentials(credentials.NewClientTLSFromCert(roots, "")))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}()
	c := pb.NewShortenerServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var headers metadata.MD
	in := &pb.URLShortenRequest{Url: "https://example.org"}
	out, err := c.ShortenURL(ctx, in, grpc.Header(&headers))
	if err != nil {
		t.Fatal(err)
	}
	token := headers.Get("authorization")
	if len(token) != 1 {
		t.Fatal("missing token")
	}
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+token[0])
	list, err := c.ListUserURLs(ctx, &emptypb.Empty{})
	if err != nil || len(list.GetUrl()) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
	item := list.GetUrl()[0]
	if item.GetOriginalUrl() != in.GetUrl() || item.GetShortUrl() != out.GetResult() {
		t.Fatal(item)
	}
	id, ok := strings.CutPrefix(item.GetShortUrl(), "https://short/")
	if !ok || id == "" {
		t.Fatalf("invalid short URL %q", item.GetShortUrl())
	}
	expand := &pb.URLExpandRequest{Id: id}
	result, err := c.ExpandURL(ctx, expand)
	if err != nil || result.GetResult() != in.Url {
		t.Fatalf("expand %s: %v", expand.GetId(), err)
	}
}
