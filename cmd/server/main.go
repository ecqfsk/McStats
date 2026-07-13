package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mcstats/api/internal/cache"
	"github.com/mcstats/api/internal/config"
	"github.com/mcstats/api/internal/handlers"
	"github.com/mcstats/api/internal/mcping"
	"github.com/mcstats/api/internal/services"
	"github.com/mcstats/api/internal/store"
)

func main() {
	cfg := config.Load()

	st, err := store.NewSQLite(cfg.DBPath)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer st.Close()

	statusCache := cache.New(cfg.CacheTTL)
	pinger := mcping.NewPinger(cfg.PingTimeout)
	svc := services.NewStatusService(pinger, statusCache, st)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if len(cfg.DefaultServers) > 0 {
		if err := svc.EnsureDefaults(ctx, cfg.DefaultServers); err != nil {
			log.Printf("defaults: %v", err)
		} else {
			log.Printf("servidores padrão: %v", cfg.DefaultServers)
		}
	}

	poller := services.NewPoller(svc, st, cfg.PollInterval, cfg.HistoryRetention)
	go poller.Run(ctx)

	h := handlers.New(svc, cfg)
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      h.Routes(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("mcstats-api v%s ouvindo em http://localhost:%s", handlers.APIVersion, cfg.Port)
		log.Printf("cache TTL=%s | ping timeout=%s | poll=%s | db=%s",
			cfg.CacheTTL, cfg.PingTimeout, cfg.PollInterval, cfg.DBPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("encerrando...")

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	log.Println("bye")
}
