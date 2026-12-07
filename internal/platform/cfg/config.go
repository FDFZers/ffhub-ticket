// Package cfg 加载 ffhub-ticket 运行配置。
package cfg

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// C 是全局配置单例，由 LoadConfig 初始化；其它包通过 cfg.C 读取。
var C *Config

// Config 汇总运行所需的全部配置。字段后的注释标注对应环境变量与默认值。
type Config struct {
	PostgresURL string // PostgreSQL 连接串，必填：POSTGRESQL_URL
	RedisURL    string // Redis 连接串，必填：REDIS_URL

	SharedDir           string        // 与 student-id 共享的目录，默认 ./shared：SHARED_DIR
	StudentIDIssuer     string        // student-id JWT issuer，固定 fdfz-student-id
	StudentIDClaimsURL  string        // student-id 权限接口，由 API base 派生
	StudentIDAPIBaseURL string        // student-id API 根地址，必填：STUDENT_ID_API_BASE_URL
	StudentIDTimeout    time.Duration // student-id 请求超时，默认 10s：STUDENT_ID_TIMEOUT
	StudentIDClaimsTTL  time.Duration // 权限缓存时长，默认 1m：STUDENT_ID_CLAIMS_TTL
	StudentIDAppSecret  string        // student-id 工单应用密钥，必填：FFHUB_TICKET_APP_SECRET

	TrustedProxies []string // 可信反向代理列表（逗号分隔）：TRUSTED_PROXIES
}

func LoadConfig() error {
	studentIDBase := strings.TrimRight(os.Getenv("STUDENT_ID_API_BASE_URL"), "/")
	c := &Config{
		PostgresURL:         os.Getenv("POSTGRESQL_URL"),
		RedisURL:            os.Getenv("REDIS_URL"),
		SharedDir:           env("SHARED_DIR", "./shared"),
		StudentIDIssuer:     "fdfz-student-id",
		StudentIDClaimsURL:  studentIDBase + "/api/v1/auth/claims",
		StudentIDAPIBaseURL: studentIDBase,
		StudentIDTimeout:    envDur("STUDENT_ID_TIMEOUT", 10*time.Second),
		StudentIDClaimsTTL:  envDur("STUDENT_ID_CLAIMS_TTL", time.Minute),
		StudentIDAppSecret:  os.Getenv("FFHUB_TICKET_APP_SECRET"),
	}
	c.TrustedProxies = splitList(os.Getenv("TRUSTED_PROXIES"))

	if c.PostgresURL == "" || c.RedisURL == "" {
		return fmt.Errorf("POSTGRESQL_URL and REDIS_URL are required")
	}
	if c.StudentIDAPIBaseURL == "" {
		return fmt.Errorf("STUDENT_ID_API_BASE_URL is required")
	}
	if c.StudentIDAppSecret == "" {
		return fmt.Errorf("FFHUB_TICKET_APP_SECRET is required")
	}
	C = c
	return nil
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envDur(key string, def time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

func envInt(key string, def int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def
	}
	var v int
	if _, err := fmt.Sscanf(raw, "%d", &v); err != nil {
		return def
	}
	return v
}

func splitList(raw string) []string {
	out := make([]string, 0)
	for part := range strings.SplitSeq(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
