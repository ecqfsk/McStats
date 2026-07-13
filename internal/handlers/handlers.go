package handlers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"
	"github.com/mcstats/api/internal/config"
	"github.com/mcstats/api/internal/middleware"
	"github.com/mcstats/api/internal/models"
	"github.com/mcstats/api/internal/services"
	"github.com/mcstats/api/web"
)

const APIVersion = "1.0.0"

// Handler holds HTTP handlers for the stats API.
type Handler struct {
	svc       *services.StatusService
	cfg       *config.Config
	startedAt time.Time
}

func New(svc *services.StatusService, cfg *config.Config) *Handler {
	return &Handler{
		svc:       svc,
		cfg:       cfg,
		startedAt: time.Now(),
	}
}

// Routes mounts all endpoints.
func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Recover)
	r.Use(middleware.Logger)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   h.cfg.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: false,
		MaxAge:           300,
	}))
	r.Use(middleware.NewRateLimiter(h.cfg.RateLimitPerMin).Middleware)

	r.Get("/health", h.Health)
	r.Get("/api", h.APIIndex)
	r.Get("/api/v1", h.APIIndex)

	r.Route("/api/v1", func(r chi.Router) {
		// Live status (any address)
		r.Get("/status", h.StatusQuery)
		r.Get("/status/{address}", h.StatusPath)
		r.Post("/status/batch", h.StatusBatch)

		// UDP query (optional protocol)
		r.Get("/query/{address}", h.QueryUDP)

		// Tracked servers + history
		r.Get("/servers", h.ListServers)
		r.Post("/servers", h.CreateServer)
		r.Get("/servers/{id}", h.GetServer)
		r.Delete("/servers/{id}", h.DeleteServer)
		r.Get("/servers/{id}/status", h.ServerStatus)
		r.Get("/servers/{id}/history", h.ServerHistory)
		r.Get("/servers/{id}/stats", h.ServerStats)
	})

	// Dashboard UI (embedded)
	staticFS, err := fs.Sub(web.FS, ".")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(staticFS))
	r.Handle("/static/*", http.StripPrefix("/static/", fileServer))
	r.Get("/", h.Dashboard)

	return r
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	data, err := web.FS.ReadFile("index.html")
	if err != nil {
		http.Error(w, "dashboard unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func (h *Handler) APIIndex(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":    "mcstats-api",
		"version": APIVersion,
		"ui":      "/",
		"docs": map[string]string{
			"health":         "GET /health",
			"status":         "GET /api/v1/status?address=host:port",
			"status_path":    "GET /api/v1/status/{address}",
			"status_batch":   "POST /api/v1/status/batch",
			"query":          "GET /api/v1/query/{address}",
			"servers":        "GET|POST /api/v1/servers",
			"server":         "GET|DELETE /api/v1/servers/{id}",
			"server_status":  "GET /api/v1/servers/{id}/status",
			"server_history": "GET /api/v1/servers/{id}/history",
			"server_stats":   "GET /api/v1/servers/{id}/stats",
		},
	})
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	count, _ := h.svc.CountServers(r.Context())
	writeJSON(w, http.StatusOK, models.HealthResponse{
		Status:    "ok",
		Version:   APIVersion,
		Uptime:    time.Since(h.startedAt).Round(time.Second).String(),
		Tracked:   count,
		Timestamp: time.Now().UTC(),
	})
}

// StatusQuery: GET /api/v1/status?address=host:port&force=true
func (h *Handler) StatusQuery(w http.ResponseWriter, r *http.Request) {
	address := r.URL.Query().Get("address")
	if address == "" {
		address = r.URL.Query().Get("host")
		if port := r.URL.Query().Get("port"); port != "" && address != "" {
			address = address + ":" + port
		}
	}
	if address == "" {
		writeError(w, http.StatusBadRequest, "parâmetro address (ou host) é obrigatório", "")
		return
	}
	force := r.URL.Query().Get("force") == "true" || r.URL.Query().Get("force") == "1"
	h.respondStatus(w, r, address, force)
}

// StatusPath: GET /api/v1/status/{address}  (address may be host:port URL-encoded)
func (h *Handler) StatusPath(w http.ResponseWriter, r *http.Request) {
	address := chi.URLParam(r, "address")
	force := r.URL.Query().Get("force") == "true" || r.URL.Query().Get("force") == "1"
	h.respondStatus(w, r, address, force)
}

func (h *Handler) respondStatus(w http.ResponseWriter, r *http.Request, address string, force bool) {
	status, err := h.svc.GetStatus(r.Context(), address, force)
	if err != nil {
		writeError(w, http.StatusBadRequest, "endereço inválido", err.Error())
		return
	}
	// ?favicon=false omits the large base64 payload
	if r.URL.Query().Get("favicon") == "false" || r.URL.Query().Get("favicon") == "0" {
		cp := *status
		cp.Favicon = ""
		status = &cp
	}
	writeJSON(w, http.StatusOK, status)
}

// StatusBatch: POST /api/v1/status/batch  {"addresses":["a","b"]}
func (h *Handler) StatusBatch(w http.ResponseWriter, r *http.Request) {
	var req models.BatchStatusRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido", err.Error())
		return
	}
	force := r.URL.Query().Get("force") == "true"
	results, err := h.svc.BatchStatus(r.Context(), req.Addresses, force)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"count":   len(results),
		"results": results,
	})
}

// QueryUDP: GET /api/v1/query/{address}
func (h *Handler) QueryUDP(w http.ResponseWriter, r *http.Request) {
	address := chi.URLParam(r, "address")
	res, err := h.svc.QueryUDP(r.Context(), address)
	if err != nil {
		writeError(w, http.StatusBadGateway, "query UDP falhou", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) ListServers(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListServers(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "falha ao listar servidores", err.Error())
		return
	}
	if list == nil {
		list = []models.TrackedServer{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": list, "count": len(list)})
}

func (h *Handler) CreateServer(w http.ResponseWriter, r *http.Request) {
	var req models.CreateServerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido", err.Error())
		return
	}
	if req.Address == "" {
		writeError(w, http.StatusBadRequest, "address é obrigatório", "")
		return
	}
	srv, err := h.svc.CreateServer(r.Context(), req.Name, req.Address)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), "")
		return
	}
	writeJSON(w, http.StatusCreated, srv)
}

func (h *Handler) GetServer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	srv, err := h.svc.GetServer(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "servidor não encontrado", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "erro ao buscar servidor", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, srv)
}

func (h *Handler) DeleteServer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.svc.DeleteServer(r.Context(), id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "servidor não encontrado", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "erro ao remover servidor", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ServerStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	srv, err := h.svc.GetServer(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "servidor não encontrado", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "erro ao buscar servidor", err.Error())
		return
	}
	force := r.URL.Query().Get("force") == "true"
	h.respondStatus(w, r, srv.Address, force)
}

func (h *Handler) ServerHistory(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	from, to := parseTimeRange(r)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	hist, err := h.svc.GetHistory(r.Context(), id, from, to, limit)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "servidor não encontrado", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "erro ao buscar histórico", err.Error())
		return
	}
	if hist == nil {
		hist = []models.HistoryPoint{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"server_id": id,
		"from":      from,
		"to":        to,
		"count":     len(hist),
		"history":   hist,
	})
}

func (h *Handler) ServerStats(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	from, to := parseTimeRange(r)
	includeCurrent := r.URL.Query().Get("current") != "false"

	stats, err := h.svc.GetStats(r.Context(), id, from, to, includeCurrent)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "servidor não encontrado", "")
			return
		}
		writeError(w, http.StatusInternalServerError, "erro ao calcular estatísticas", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func parseTimeRange(r *http.Request) (from, to time.Time) {
	to = time.Now().UTC()
	from = to.Add(-24 * time.Hour)

	if v := r.URL.Query().Get("to"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			to = t.UTC()
		}
	}
	if v := r.URL.Query().Get("from"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			from = t.UTC()
		}
	}
	// Shortcuts: ?hours=6  ?days=7
	if h := r.URL.Query().Get("hours"); h != "" {
		if n, err := strconv.Atoi(h); err == nil && n > 0 {
			from = to.Add(-time.Duration(n) * time.Hour)
		}
	}
	if d := r.URL.Query().Get("days"); d != "" {
		if n, err := strconv.Atoi(d); err == nil && n > 0 {
			from = to.Add(-time.Duration(n) * 24 * time.Hour)
		}
	}
	return from, to
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg, details string) {
	writeJSON(w, code, models.ErrorResponse{Error: msg, Details: details})
}
