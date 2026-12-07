// Command server 启动 ffhub-ticket API 与健康检查服务。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/lmittmann/tint"
	sloggin "github.com/samber/slog-gin"

	"ffhub-ticket/internal/api/router"
	"ffhub-ticket/internal/platform/cfg"
	cryptosvc "ffhub-ticket/internal/platform/crypto"
	"ffhub-ticket/internal/platform/db"
	"ffhub-ticket/internal/service/notify"
	"ffhub-ticket/internal/service/permsync"
	"ffhub-ticket/internal/service/studentid"
)

func main() {
	var logger *slog.Logger
	if cfg.IsProd {
		logger = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
		gin.SetMode(gin.ReleaseMode)
	} else {
		logger = slog.New(tint.NewTextHandler(os.Stdout, &tint.Options{Level: slog.LevelDebug, TimeFormat: "2006-01-02 15:04:05"}))
	}
	slog.SetDefault(logger)

	slog.Info("Starting ffhub-ticket backend", "commit", cfg.Commit, "build_time", cfg.BuildTime, "is_prod", cfg.IsProd)

	if !cfg.IsProd {
		if err := godotenv.Load(); err != nil {
			slog.Warn("Error loading .env file", "error", err)
		}
	}

	if err := cfg.LoadConfig(); err != nil {
		slog.Error("Error loading config", "error", err)
		os.Exit(1)
	}

	// 从共享目录加载 student-id 的 JWT 公钥；本服务不签发令牌，不需要私钥。
	if err := cryptosvc.LoadJWTKeys(); err != nil {
		slog.Error("Error initializing jwt keys", "error", err)
		os.Exit(1)
	}

	pg, err := db.NewDB()
	if err != nil {
		slog.Error("Error initializing PostgreSQL", "error", err)
		os.Exit(1)
	}
	rdb, err := db.NewRDB()
	if err != nil {
		slog.Error("Error initializing Redis", "error", err)
		os.Exit(1)
	}
	db.R = &db.Repo{PDB: pg, RDB: rdb}

	if err := db.RunMigrations(); err != nil {
		slog.Error("Error running database migrations", "error", err)
		os.Exit(1)
	}
	slog.Info("Database migrations completed")

	studentid.Init()
	notify.Init()
	var syncErr error
	for attempt := 1; attempt <= 10; attempt++ {
		syncErr = permsync.Sync(context.Background())
		if syncErr == nil {
			break
		}
		slog.Warn("Failed to sync ticket permissions", "attempt", attempt, "error", syncErr)
		if attempt < 10 {
			time.Sleep(3 * time.Second)
		}
	}
	if syncErr != nil {
		slog.Error("Error syncing ticket permissions", "error", syncErr)
		os.Exit(1)
	}

	// 主服务与健康检查服务分开监听：前者对外，后者供容器探针使用。
	r, healthcheckR := gin.New(), gin.New()
	r.Use(sloggin.New(logger))
	r.Use(gin.Recovery())
	healthcheckR.Use(gin.Recovery())

	if proxies := cfg.C.TrustedProxies; len(proxies) > 0 {
		if err := r.SetTrustedProxies(proxies); err != nil {
			slog.Error("Error setting trusted proxies", "error", err)
		}
	} else {
		if err := r.SetTrustedProxies(nil); err != nil {
			slog.Error("Error setting trusted proxies", "error", err)
		}
	}
	_ = healthcheckR.SetTrustedProxies(nil)

	router.InitRouter(r)
	router.InitHealthCheckRouter(healthcheckR)

	srv := &http.Server{
		Addr:              ":11420",
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}
	healthcheckSrv := &http.Server{
		Addr:              ":8080",
		Handler:           healthcheckR,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("Starting API server on port 11420")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("API server startup failed", "error", err)
			os.Exit(1)
		}
	}()

	// 健康检查端口仅在生产环境开启，与 student-id 的部署方式保持一致。
	if cfg.IsProd {
		go func() {
			slog.Info("Starting healthcheck server on port 8080")
			if err := healthcheckSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Error("Healthcheck server startup failed", "error", err)
			}
		}()
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	slog.Info("ffhub-ticket shutting down")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("API server shutdown failed", "error", err)
	}
	if err := healthcheckSrv.Shutdown(ctx); err != nil {
		slog.Error("Healthcheck server shutdown failed", "error", err)
	}
	if db.R != nil && db.R.RDB != nil {
		if err := db.R.RDB.Close(); err != nil {
			slog.Warn("Failed to close Redis client", "error", err)
		}
	}
	if db.R != nil && db.R.PDB != nil {
		db.R.PDB.Close()
	}
}
