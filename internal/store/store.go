package store

import (
	"context"
	"time"

	"github.com/mcstats/api/internal/models"
)

// Store persists tracked servers and history samples.
type Store interface {
	// Servers
	ListServers(ctx context.Context) ([]models.TrackedServer, error)
	GetServer(ctx context.Context, id string) (*models.TrackedServer, error)
	GetServerByAddress(ctx context.Context, address string) (*models.TrackedServer, error)
	CreateServer(ctx context.Context, s models.TrackedServer) (*models.TrackedServer, error)
	UpdateServer(ctx context.Context, s models.TrackedServer) (*models.TrackedServer, error)
	DeleteServer(ctx context.Context, id string) error
	CountServers(ctx context.Context) (int, error)

	// History
	AddHistory(ctx context.Context, serverID string, point models.HistoryPoint) error
	GetHistory(ctx context.Context, serverID string, from, to time.Time, limit int) ([]models.HistoryPoint, error)
	GetStats(ctx context.Context, serverID string, from, to time.Time) (*models.ServerStats, error)
	PurgeHistory(ctx context.Context, before time.Time) (int64, error)

	Close() error
}
