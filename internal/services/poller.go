package services

import (
	"context"
	"log"
	"time"

	"github.com/mcstats/api/internal/store"
)

// Poller periodically pings tracked servers and records history.
type Poller struct {
	svc       *StatusService
	store     store.Store
	interval  time.Duration
	retention time.Duration
}

func NewPoller(svc *StatusService, st store.Store, interval, retention time.Duration) *Poller {
	if interval <= 0 {
		interval = time.Minute
	}
	if retention <= 0 {
		retention = 30 * 24 * time.Hour
	}
	return &Poller{
		svc:       svc,
		store:     st,
		interval:  interval,
		retention: retention,
	}
}

// Run blocks until ctx is cancelled, polling on each tick.
func (p *Poller) Run(ctx context.Context) {
	// First poll shortly after start
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Second):
		p.tick(ctx)
	}

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	purgeTicker := time.NewTicker(6 * time.Hour)
	defer purgeTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.tick(ctx)
		case <-purgeTicker.C:
			p.purge(ctx)
		}
	}
}

func (p *Poller) tick(ctx context.Context) {
	servers, err := p.store.ListServers(ctx)
	if err != nil {
		log.Printf("[poller] list servers: %v", err)
		return
	}

	for _, srv := range servers {
		if !srv.Enabled {
			continue
		}
		// Per-server timeout so one slow host doesn't block all
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		status, err := p.svc.RecordSample(cctx, srv)
		cancel()
		if err != nil {
			log.Printf("[poller] sample %s: %v", srv.Address, err)
			continue
		}
		if status != nil && !status.Online {
			log.Printf("[poller] %s offline", srv.Address)
		}
	}
}

func (p *Poller) purge(ctx context.Context) {
	before := time.Now().UTC().Add(-p.retention)
	n, err := p.store.PurgeHistory(ctx, before)
	if err != nil {
		log.Printf("[poller] purge: %v", err)
		return
	}
	if n > 0 {
		log.Printf("[poller] purged %d history rows older than %s", n, before.Format(time.RFC3339))
	}
}
