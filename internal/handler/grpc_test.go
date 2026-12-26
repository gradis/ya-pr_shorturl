package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	pb "github.com/gradis/ya-pr_shorturl/api/shortener"
	"github.com/gradis/ya-pr_shorturl/internal/repository"
	"github.com/gradis/ya-pr_shorturl/internal/service"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestSharedListener(t *testing.T) {
	svc := service.NewURLService(repository.NewMemoryRepository(), "http://short", zap.NewNop())
	defer svc.Close()
	server := httptest.NewUnstartedServer(WithGRPC(http.NotFoundHandler(), svc, "test"))
	server.Config.Protocols = new(http.Protocols)
	server.Config.Protocols.SetUnencryptedHTTP2(true)
	server.Config.Protocols.SetHTTP1(true)
	server.Start()
	defer server.Close()
	res, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 404 {
		t.Fatal("HTTP handler not reached")
	}
	conn, err := grpc.NewClient(server.Listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}()
	client := pb.NewShortenerServiceClient(conn)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var headers metadata.MD
	req := &pb.URLShortenRequest{Url: "https://example.org/a"}
	shortened, err := client.ShortenURL(ctx, req, grpc.Header(&headers))
	if err != nil {
		t.Fatal(err)
	}
	tokens := headers.Get("authorization")
	if len(tokens) != 1 {
		t.Fatal("missing authorization")
	}
	owner := metadata.AppendToOutgoingContext(ctx, "authorization", tokens[0])
	again, err := client.ShortenURL(owner, req)
	if err != nil || again.GetResult() != shortened.GetResult() {
		t.Fatalf("duplicate: %v %v", again, err)
	}
	expanded, err := client.ExpandURL(owner, &pb.URLExpandRequest{Id: strings.TrimPrefix(shortened.GetResult(), "http://short/")})
	if err != nil || expanded.GetResult() != req.Url {
		t.Fatalf("expand: %v %v", expanded, err)
	}
	list, err := client.ListUserURLs(owner, &emptypb.Empty{})
	if err != nil || len(list.GetUrl()) != 1 || list.Url[0].GetOriginalUrl() != req.Url || list.Url[0].GetShortUrl() != shortened.Result {
		t.Fatalf("list: %v %v", list, err)
	}
	other, err := client.ListUserURLs(ctx, &emptypb.Empty{})
	if err != nil || len(other.GetUrl()) != 0 {
		t.Fatal("another user sees URLs")
	}
	_, err = client.ListUserURLs(metadata.AppendToOutgoingContext(ctx, "authorization", "invalid"), &emptypb.Empty{})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatal(err)
	}
	_, err = client.ShortenURL(owner, &pb.URLShortenRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatal(err)
	}
	_, err = client.ExpandURL(owner, &pb.URLExpandRequest{Id: "missing"})
	if status.Code(err) != codes.NotFound {
		t.Fatal(err)
	}
}
