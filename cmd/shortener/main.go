package main

import (
	"context"
	"net/http"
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

	defer func() {
		_ = logg.Sync()
	}()

	cfg := config.Parse()

	storage, err := createStorage(
		context.Background(),
		*cfg,
	)
	if err != nil {
		logg.Fatal(
			"failed to initialize storage",
			zap.Error(err),
		)
	}
	defer storage.Close()

	urlService := service.NewURLService(storage, cfg.BaseURL, logg)
	defer urlService.Close()

	var observers []audit.Observer
	if cfg.AuditFile != "" {
		fileObserver, err := audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			logg.Fatal("failed to initialize file audit", zap.Error(err))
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
			logg.Fatal("failed to initialize HTTP audit", zap.Error(err))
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

	server := &http.Server{Addr: cfg.ServerAddress, Handler: router, ReadHeaderTimeout: 5 * time.Second}
	if err := serve(server, cfg.EnableHTTPS); err != nil {
		logg.Fatal(
			"failed to run HTTP server",
			zap.String("server_address", cfg.ServerAddress),
			zap.Error(err),
		)
	}
}
