package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gradis/ya-pr_shorturl/internal/audit"
	"github.com/gradis/ya-pr_shorturl/internal/config"
	"github.com/gradis/ya-pr_shorturl/internal/handler"
	"github.com/gradis/ya-pr_shorturl/internal/logger"
	"github.com/gradis/ya-pr_shorturl/internal/middleware"
	"github.com/gradis/ya-pr_shorturl/internal/service"
	"go.uber.org/zap"
)

func main() {
	printBuildInfo()
	logg, err := logger.New()
	if err != nil {
		panic(err)
	}

	if err := run(logg); err != nil {
		logg.Fatal("shortener failed", zap.Error(err))
	}
	_ = logg.Sync()
}

func run(logg *zap.Logger) error {
	cfg, err := config.Parse()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	storage, err := createStorage(
		context.Background(),
		*cfg,
	)
	if err != nil {
		return fmt.Errorf("initialize storage: %w", err)
	}
	defer storage.Close()

	urlService := service.NewURLService(storage, cfg.BaseURL, logg)
	defer urlService.Close()

	var observers []audit.Observer
	if cfg.AuditFile != "" {
		fileObserver, err := audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			return fmt.Errorf("initialize file audit: %w", err)
		}
		defer func() {
			if err := fileObserver.Close(); err != nil {
				logg.Error("failed to close file audit", zap.Error(err))
			}
		}()
		observers = append(observers, fileObserver)
	}
	if cfg.AuditURL != "" {
		httpObserver, err := audit.NewHTTPObserver(cfg.AuditURL)
		if err != nil {
			return fmt.Errorf("initialize HTTP audit: %w", err)
		}
		observers = append(observers, httpObserver)
	}
	publisher := audit.NewPublisher(logg, observers...)
	defer publisher.Close()
	urlHandler := handler.NewURLHandler(urlService, logg, publisher)
	pingHandler := handler.NewPingHandler(storage, logg)

	router := gin.New()

	router.Use(gin.Recovery())
	router.Use(middleware.RequestLogger(logg))
	router.Use(middleware.Gzip())
	router.GET("/api/internal/stats", handler.Stats(storage, cfg.TrustedSubnet, cfg.TrustedProxy))
	router.Use(middleware.Authentication(cfg.AuthSecret))

	router.HandleMethodNotAllowed = true

	urlHandler.RegisterRoutes(router)
	pingHandler.RegisterRoutes(router)

	router.NoRoute(func(c *gin.Context) {
		c.String(http.StatusBadRequest, "bad request")
	})

	router.NoMethod(func(c *gin.Context) {
		c.String(http.StatusBadRequest, "bad request")
	})

	server := &http.Server{Addr: cfg.ServerAddress, Handler: handler.WithGRPC(router, urlService, cfg.AuthSecret), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	server.Protocols = new(http.Protocols)
	server.Protocols.SetHTTP1(true)
	server.Protocols.SetHTTP2(cfg.EnableHTTPS)
	server.Protocols.SetUnencryptedHTTP2(!cfg.EnableHTTPS)
	if cfg.EnableHTTPS {
		server.TLSConfig, err = serverTLS(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return fmt.Errorf("configure TLS: %w", err)
		}
	}
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()
	// Allow the entire read and write budget plus time for Shutdown to observe idle connections.
	shutdownTimeout := server.ReadTimeout + server.WriteTimeout + time.Second
	return runServer(ctx, stop, server, listener, shutdownTimeout)
}

// runServer stops accepting requests and gives active handlers time to finish.
func runServer(ctx context.Context, stop context.CancelFunc, server *http.Server, listener net.Listener, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() {
		if server.TLSConfig != nil {
			done <- server.ServeTLS(listener, "", "")
		} else {
			done <- server.Serve(listener)
		}
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		stop()
	}
	shutdown, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := server.Shutdown(shutdown)
	if err != nil {
		err = errors.Join(err, server.Close())
	}
	if serveErr := <-done; !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}
