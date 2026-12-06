// Package healthcheck 提供 /ping 与 /healthz 探针，检查 PostgreSQL 与 Redis。
package healthcheck

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"ffhub-ticket/internal/api/httpx"
	"ffhub-ticket/internal/platform/db"
)

// HealthStatus 是 /healthz 的响应体。
type HealthStatus struct {
	Status    string           `json:"status"`
	Timestamp string           `json:"timestamp"`
	Checks    map[string]Check `json:"checks,omitempty"`
}

// Check 是单个依赖的检查结果。
type Check struct {
	Status   string `json:"status"`
	Message  string `json:"message,omitempty"`
	Duration string `json:"duration,omitempty"`
}

const timeout = 2 * time.Second

func check(ctx context.Context) HealthStatus {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result := HealthStatus{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Checks:    make(map[string]Check),
	}
	repo := db.R

	var mu sync.Mutex
	var wg sync.WaitGroup
	allUp := true

	wg.Go(func() {
		start := time.Now()
		check := Check{}
		if repo == nil || repo.PDB == nil {
			check = Check{Status: "DOWN", Message: "postgres connection is nil"}
		} else if err := repo.PDB.Ping(ctx); err != nil {
			check = Check{Status: "DOWN", Message: err.Error(), Duration: time.Since(start).String()}
		} else {
			check = Check{Status: "UP", Duration: time.Since(start).String()}
		}
		mu.Lock()
		result.Checks["postgres"] = check
		if check.Status != "UP" {
			allUp = false
		}
		mu.Unlock()
	})

	wg.Go(func() {
		start := time.Now()
		check := Check{}
		if repo == nil || repo.RDB == nil {
			check = Check{Status: "DOWN", Message: "redis client is nil"}
		} else if err := repo.RDB.Ping(ctx).Err(); err != nil {
			check = Check{Status: "DOWN", Message: err.Error(), Duration: time.Since(start).String()}
		} else {
			check = Check{Status: "UP", Duration: time.Since(start).String()}
		}
		mu.Lock()
		result.Checks["redis"] = check
		if check.Status != "UP" {
			allUp = false
		}
		mu.Unlock()
	})

	wg.Wait()
	if allUp {
		result.Status = "UP"
	} else {
		result.Status = "DOWN"
	}
	return result
}

// RegisterHealthCheckRoutes 注册 /ping 与 /healthz；任一依赖 DOWN 时 /healthz 返回 503。
func RegisterHealthCheckRoutes(r *gin.Engine) {
	r.GET("/ping", func(c *gin.Context) { httpx.RespondOK(c) })
	r.GET("/healthz", func(c *gin.Context) {
		status := check(c.Request.Context())
		code := http.StatusOK
		if status.Status != "UP" {
			code = http.StatusServiceUnavailable
		}
		c.JSON(code, status)
	})
}
