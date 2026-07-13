package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mcstats/api/internal/cache"
	"github.com/mcstats/api/internal/mcping"
	"github.com/mcstats/api/internal/models"
	"github.com/mcstats/api/internal/store"
)

// StatusService handles live pings, tracking, and history aggregation.
type StatusService struct {
	pinger  *mcping.Pinger
	querier *mcping.Querier
	cache   *cache.StatusCache
	store   store.Store
}

func NewStatusService(pinger *mcping.Pinger, c *cache.StatusCache, st store.Store) *StatusService {
	return &StatusService{
		pinger:  pinger,
		querier: mcping.NewQuerier(pinger.Timeout),
		cache:   c,
		store:   st,
	}
}

// GetStatus pings a server address, using cache unless force=true.
func (s *StatusService) GetStatus(ctx context.Context, address string, force bool) (*models.ServerStatus, error) {
	parsed, err := mcping.ParseAddress(address)
	if err != nil {
		return nil, err
	}
	key := parsed.Address

	if !force {
		if cached, ok := s.cache.Get(key); ok {
			return cached, nil
		}
	}

	status, err := s.pinger.PingHost(ctx, parsed.Host, parsed.Port)
	if err != nil {
		return nil, err
	}
	s.cache.Set(key, status)
	return status, nil
}

// BatchStatus pings multiple addresses concurrently.
func (s *StatusService) BatchStatus(ctx context.Context, addresses []string, force bool) ([]*models.ServerStatus, error) {
	if len(addresses) == 0 {
		return nil, fmt.Errorf("lista de endereços vazia")
	}
	if len(addresses) > 50 {
		return nil, fmt.Errorf("máximo de 50 endereços por batch")
	}

	out := make([]*models.ServerStatus, len(addresses))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 10) // concurrency limit

	for i, addr := range addresses {
		wg.Add(1)
		go func(i int, addr string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			st, err := s.GetStatus(ctx, addr, force)
			if err != nil {
				parsed, _ := mcping.ParseAddress(addr)
				out[i] = &models.ServerStatus{
					Online:    false,
					Host:      parsed.Host,
					Port:      parsed.Port,
					Address:   parsed.Address,
					Error:     err.Error(),
					QueriedAt: time.Now().UTC(),
				}
				return
			}
			out[i] = st
		}(i, addr)
	}
	wg.Wait()
	return out, nil
}

// QueryUDP runs Minecraft UDP full query (requires enable-query on the server).
func (s *StatusService) QueryUDP(ctx context.Context, address string) (*mcping.QueryResult, error) {
	parsed, err := mcping.ParseAddress(address)
	if err != nil {
		return nil, err
	}
	return s.querier.FullQuery(ctx, parsed.Host, parsed.Port)
}

// ListServers returns all tracked servers.
func (s *StatusService) ListServers(ctx context.Context) ([]models.TrackedServer, error) {
	return s.store.ListServers(ctx)
}

// GetServer returns a tracked server by ID.
func (s *StatusService) GetServer(ctx context.Context, id string) (*models.TrackedServer, error) {
	return s.store.GetServer(ctx, id)
}

// CreateServer registers a new tracked server.
func (s *StatusService) CreateServer(ctx context.Context, name, address string) (*models.TrackedServer, error) {
	parsed, err := mcping.ParseAddress(address)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = parsed.Host
	}

	if existing, err := s.store.GetServerByAddress(ctx, parsed.Address); err == nil && existing != nil {
		return nil, fmt.Errorf("servidor já registrado: %s", parsed.Address)
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	srv := models.TrackedServer{
		Name:    name,
		Host:    parsed.Host,
		Port:    parsed.Port,
		Address: parsed.Address,
		Enabled: true,
	}
	return s.store.CreateServer(ctx, srv)
}

// DeleteServer removes a tracked server and its history.
func (s *StatusService) DeleteServer(ctx context.Context, id string) error {
	return s.store.DeleteServer(ctx, id)
}

// GetHistory returns historical samples for a tracked server.
func (s *StatusService) GetHistory(ctx context.Context, id string, from, to time.Time, limit int) ([]models.HistoryPoint, error) {
	if _, err := s.store.GetServer(ctx, id); err != nil {
		return nil, err
	}
	return s.store.GetHistory(ctx, id, from, to, limit)
}

// GetStats returns aggregated statistics for a tracked server.
func (s *StatusService) GetStats(ctx context.Context, id string, from, to time.Time, includeCurrent bool) (*models.ServerStats, error) {
	stats, err := s.store.GetStats(ctx, id, from, to)
	if err != nil {
		return nil, err
	}
	if includeCurrent {
		srv, err := s.store.GetServer(ctx, id)
		if err == nil {
			if st, err := s.GetStatus(ctx, srv.Address, false); err == nil {
				stats.Current = st
			}
		}
	}
	return stats, nil
}

// RecordSample pings a tracked server and stores a history point.
// History is always written (even when offline) using a fresh short DB context
// so a slow/expired ping context cannot block the insert.
func (s *StatusService) RecordSample(ctx context.Context, srv models.TrackedServer) (*models.ServerStatus, error) {
	status, err := s.GetStatus(ctx, srv.Address, true)
	if err != nil {
		// Still record an offline point so uptime stats stay accurate
		status = &models.ServerStatus{
			Online:    false,
			Host:      srv.Host,
			Port:      srv.Port,
			Address:   srv.Address,
			Error:     err.Error(),
			QueriedAt: time.Now().UTC(),
		}
	}
	point := models.HistoryPoint{
		Timestamp:     status.QueriedAt,
		Online:        status.Online,
		PlayersOnline: status.PlayersOnline,
		PlayersMax:    status.PlayersMax,
		LatencyMs:     status.LatencyMs,
		Version:       status.Version,
	}
	dbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.store.AddHistory(dbCtx, srv.ID, point); err != nil {
		return status, err
	}
	return status, nil
}

// EnsureDefaults registers default servers if not already present.
func (s *StatusService) EnsureDefaults(ctx context.Context, addresses []string) error {
	for _, addr := range addresses {
		parsed, err := mcping.ParseAddress(addr)
		if err != nil {
			continue
		}
		_, err = s.store.GetServerByAddress(ctx, parsed.Address)
		if errors.Is(err, sql.ErrNoRows) {
			_, _ = s.CreateServer(ctx, parsed.Host, parsed.Address)
		}
	}
	return nil
}

// CountServers returns the number of tracked servers.
func (s *StatusService) CountServers(ctx context.Context) (int, error) {
	return s.store.CountServers(ctx)
}
