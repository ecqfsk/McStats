package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/mcstats/api/internal/models"
	_ "modernc.org/sqlite"
)

// SQLiteStore implements Store with SQLite (pure Go driver).
type SQLiteStore struct {
	db *sql.DB
}

// NewSQLite opens (or creates) the database at path.
func NewSQLite(path string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && filepath.Dir(path) != "." {
		return nil, fmt.Errorf("criar diretório db: %w", err)
	}

	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // SQLite write serialization
	db.SetMaxIdleConns(1)

	s := &SQLiteStore{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *SQLiteStore) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS servers (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	host TEXT NOT NULL,
	port INTEGER NOT NULL,
	address TEXT NOT NULL UNIQUE,
	enabled INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	server_id TEXT NOT NULL,
	timestamp TEXT NOT NULL,
	online INTEGER NOT NULL,
	players_online INTEGER NOT NULL,
	players_max INTEGER NOT NULL,
	latency_ms INTEGER,
	version TEXT,
	FOREIGN KEY (server_id) REFERENCES servers(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_history_server_ts ON history(server_id, timestamp);
`
	_, err := s.db.Exec(schema)
	return err
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) ListServers(ctx context.Context) ([]models.TrackedServer, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, host, port, address, enabled, created_at, updated_at
		FROM servers ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.TrackedServer
	for rows.Next() {
		srv, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *srv)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetServer(ctx context.Context, id string) (*models.TrackedServer, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, host, port, address, enabled, created_at, updated_at
		FROM servers WHERE id = ?`, id)
	return scanServer(row)
}

func (s *SQLiteStore) GetServerByAddress(ctx context.Context, address string) (*models.TrackedServer, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, host, port, address, enabled, created_at, updated_at
		FROM servers WHERE address = ?`, address)
	return scanServer(row)
}

func (s *SQLiteStore) CreateServer(ctx context.Context, srv models.TrackedServer) (*models.TrackedServer, error) {
	if srv.ID == "" {
		srv.ID = uuid.NewString()
	}
	now := time.Now().UTC()
	if srv.CreatedAt.IsZero() {
		srv.CreatedAt = now
	}
	srv.UpdatedAt = now
	enabled := 1
	if !srv.Enabled {
		enabled = 0
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO servers (id, name, host, port, address, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		srv.ID, srv.Name, srv.Host, srv.Port, srv.Address, enabled,
		srv.CreatedAt.Format(time.RFC3339Nano), srv.UpdatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return nil, err
	}
	return &srv, nil
}

func (s *SQLiteStore) UpdateServer(ctx context.Context, srv models.TrackedServer) (*models.TrackedServer, error) {
	srv.UpdatedAt = time.Now().UTC()
	enabled := 1
	if !srv.Enabled {
		enabled = 0
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE servers SET name=?, host=?, port=?, address=?, enabled=?, updated_at=?
		WHERE id=?`,
		srv.Name, srv.Host, srv.Port, srv.Address, enabled,
		srv.UpdatedAt.Format(time.RFC3339Nano), srv.ID,
	)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, sql.ErrNoRows
	}
	return &srv, nil
}

func (s *SQLiteStore) DeleteServer(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM servers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *SQLiteStore) CountServers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM servers`).Scan(&n)
	return n, err
}

func (s *SQLiteStore) AddHistory(ctx context.Context, serverID string, point models.HistoryPoint) error {
	var lat any
	if point.LatencyMs != nil {
		lat = *point.LatencyMs
	}
	online := 0
	if point.Online {
		online = 1
	}
	ts := point.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO history (server_id, timestamp, online, players_online, players_max, latency_ms, version)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		serverID, ts.UTC().Format(time.RFC3339Nano), online,
		point.PlayersOnline, point.PlayersMax, lat, point.Version,
	)
	return err
}

func (s *SQLiteStore) GetHistory(ctx context.Context, serverID string, from, to time.Time, limit int) ([]models.HistoryPoint, error) {
	if limit <= 0 || limit > 10000 {
		limit = 1000
	}
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-24 * time.Hour)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT timestamp, online, players_online, players_max, latency_ms, version
		FROM history
		WHERE server_id = ? AND timestamp >= ? AND timestamp <= ?
		ORDER BY timestamp ASC
		LIMIT ?`,
		serverID, from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano), limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.HistoryPoint
	for rows.Next() {
		var (
			ts      string
			online  int
			players int
			maxP    int
			lat     sql.NullInt64
			version sql.NullString
		)
		if err := rows.Scan(&ts, &online, &players, &maxP, &lat, &version); err != nil {
			return nil, err
		}
		t, _ := time.Parse(time.RFC3339Nano, ts)
		p := models.HistoryPoint{
			Timestamp:     t,
			Online:        online == 1,
			PlayersOnline: players,
			PlayersMax:    maxP,
		}
		if lat.Valid {
			v := lat.Int64
			p.LatencyMs = &v
		}
		if version.Valid {
			p.Version = version.String
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) GetStats(ctx context.Context, serverID string, from, to time.Time) (*models.ServerStats, error) {
	if to.IsZero() {
		to = time.Now().UTC()
	}
	if from.IsZero() {
		from = to.Add(-24 * time.Hour)
	}

	srv, err := s.GetServer(ctx, serverID)
	if err != nil {
		return nil, err
	}

	row := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN online = 1 THEN 1 ELSE 0 END), 0),
			COALESCE(MAX(players_online), 0),
			COALESCE(AVG(players_online), 0),
			COALESCE(AVG(CASE WHEN online = 1 THEN players_online END), 0)
		FROM history
		WHERE server_id = ? AND timestamp >= ? AND timestamp <= ?`,
		serverID, from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano),
	)

	var samples, onlineCount, peak int
	var avgAll, avgOnline float64
	if err := row.Scan(&samples, &onlineCount, &peak, &avgAll, &avgOnline); err != nil {
		return nil, err
	}

	stats := &models.ServerStats{
		ServerID:           serverID,
		Address:            srv.Address,
		Name:               srv.Name,
		PeriodFrom:         from.UTC(),
		PeriodTo:           to.UTC(),
		Samples:            samples,
		PeakPlayers:        peak,
		AvgPlayers:         avgAll,
		AvgPlayersOnline:   avgOnline,
	}
	if samples > 0 {
		stats.UptimePercent = float64(onlineCount) / float64(samples) * 100
	}

	// Peak timestamp
	if peak > 0 {
		var ts string
		err := s.db.QueryRowContext(ctx, `
			SELECT timestamp FROM history
			WHERE server_id = ? AND timestamp >= ? AND timestamp <= ? AND players_online = ?
			ORDER BY timestamp ASC LIMIT 1`,
			serverID, from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano), peak,
		).Scan(&ts)
		if err == nil {
			t, _ := time.Parse(time.RFC3339Nano, ts)
			stats.PeakAt = &t
		}
	}

	return stats, nil
}

func (s *SQLiteStore) PurgeHistory(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM history WHERE timestamp < ?`, before.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanServer(row rowScanner) (*models.TrackedServer, error) {
	var (
		s                 models.TrackedServer
		enabled           int
		created, updated  string
	)
	err := row.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Address, &enabled, &created, &updated)
	if err != nil {
		return nil, err
	}
	s.Enabled = enabled == 1
	s.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	s.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return &s, nil
}
