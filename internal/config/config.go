package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port            string
	AllowedOrigins  []string
	CacheTTL        time.Duration
	PingTimeout     time.Duration
	PollInterval    time.Duration
	HistoryRetention time.Duration
	DBPath          string
	DefaultServers  []string
	RateLimitPerMin int
}

func Load() *Config {
	cacheSec, _ := strconv.Atoi(getEnv("CACHE_TTL_SECONDS", "30"))
	pingMs, _ := strconv.Atoi(getEnv("PING_TIMEOUT_MS", "5000"))
	pollSec, _ := strconv.Atoi(getEnv("POLL_INTERVAL_SECONDS", "60"))
	histDays, _ := strconv.Atoi(getEnv("HISTORY_RETENTION_DAYS", "30"))
	rateLimit, _ := strconv.Atoi(getEnv("RATE_LIMIT_PER_MIN", "120"))

	origins := strings.Split(getEnv("CORS_ORIGINS", "*"), ",")
	for i := range origins {
		origins[i] = strings.TrimSpace(origins[i])
	}

	var defaults []string
	if raw := getEnv("DEFAULT_SERVERS", ""); raw != "" {
		for _, s := range strings.Split(raw, ",") {
			s = strings.TrimSpace(s)
			if s != "" {
				defaults = append(defaults, s)
			}
		}
	}

	return &Config{
		Port:             getEnv("PORT", "8090"),
		AllowedOrigins:   origins,
		CacheTTL:         time.Duration(cacheSec) * time.Second,
		PingTimeout:      time.Duration(pingMs) * time.Millisecond,
		PollInterval:     time.Duration(pollSec) * time.Second,
		HistoryRetention: time.Duration(histDays) * 24 * time.Hour,
		DBPath:           getEnv("DB_PATH", "data/mcstats.db"),
		DefaultServers:   defaults,
		RateLimitPerMin:  rateLimit,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
