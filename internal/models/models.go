package models

import "time"

// PlayerSample is a sample entry from the server list ping response.
type PlayerSample struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// ServerStatus is the live status of a Minecraft Java server.
type ServerStatus struct {
	Online       bool           `json:"online"`
	Host         string         `json:"host"`
	Port         int            `json:"port"`
	Address      string         `json:"address"`
	IP           string         `json:"ip,omitempty"`
	Version      string         `json:"version"`
	Protocol     int            `json:"protocol,omitempty"`
	PlayersOnline int           `json:"players_online"`
	PlayersMax   int            `json:"players_max"`
	PlayersSample []PlayerSample `json:"players_sample,omitempty"`
	MOTD         string         `json:"motd"`
	MOTDRaw      string         `json:"motd_raw,omitempty"`
	Favicon      string         `json:"favicon,omitempty"`
	LatencyMs    *int64         `json:"latency_ms"`
	SecureChat   *bool          `json:"enforces_secure_chat,omitempty"`
	QueriedAt    time.Time      `json:"queried_at"`
	Cached       bool           `json:"cached"`
	Error        string         `json:"error,omitempty"`
}

// TrackedServer is a server registered for background polling and history.
type TrackedServer struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	Address   string    `json:"address"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// CreateServerRequest registers a server for tracking.
type CreateServerRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"` // host or host:port
}

// HistoryPoint is a single historical sample.
type HistoryPoint struct {
	Timestamp     time.Time `json:"timestamp"`
	Online        bool      `json:"online"`
	PlayersOnline int       `json:"players_online"`
	PlayersMax    int       `json:"players_max"`
	LatencyMs     *int64    `json:"latency_ms"`
	Version       string    `json:"version,omitempty"`
}

// ServerStats aggregates history for a tracked server.
type ServerStats struct {
	ServerID       string     `json:"server_id"`
	Address        string     `json:"address"`
	Name           string     `json:"name"`
	PeriodFrom     time.Time  `json:"period_from"`
	PeriodTo       time.Time  `json:"period_to"`
	Samples        int        `json:"samples"`
	UptimePercent  float64    `json:"uptime_percent"`
	PeakPlayers    int        `json:"peak_players"`
	PeakAt         *time.Time `json:"peak_at,omitempty"`
	AvgPlayers     float64    `json:"avg_players"`
	AvgPlayersOnline float64  `json:"avg_players_when_online"`
	Current        *ServerStatus `json:"current,omitempty"`
}

// BatchStatusRequest queries multiple addresses at once.
type BatchStatusRequest struct {
	Addresses []string `json:"addresses"`
}

// HealthResponse is returned by GET /health.
type HealthResponse struct {
	Status    string    `json:"status"`
	Version   string    `json:"version"`
	Uptime    string    `json:"uptime"`
	Tracked   int       `json:"tracked_servers"`
	Timestamp time.Time `json:"timestamp"`
}

// ErrorResponse is a standard API error body.
type ErrorResponse struct {
	Error   string `json:"error"`
	Details string `json:"details,omitempty"`
}
