# mcstats-api

API de estatísticas para servidores **Minecraft Java Edition**, escrita em Go.

Consulta status em tempo real via **Server List Ping** (protocolo nativo TCP), opcionalmente **UDP Query**, e mantém **histórico + agregados** (pico de jogadores, uptime, médias) em SQLite.

Projeto independente — não depende de outros repositórios do workspace.

---

## Funcionalidades

- Status ao vivo: online/offline, jogadores, MOTD, versão, protocolo, latência, favicon, sample de players
- Batch de até 50 servidores em paralelo
- UDP Query (quando `enable-query=true` no `server.properties`)
- Servidores rastreados com poller em background
- Histórico e estatísticas (uptime %, peak, média)
- Cache em memória com TTL configurável
- Rate limit por IP, CORS, health check
- SQLite com driver pure-Go (sem CGO)

---

## Quick start

```bash
cd mcstats-api
go mod tidy
go run ./cmd/server
```

API em `http://localhost:8090`.

### Variáveis de ambiente

Veja `.env.example`. Principais:

| Variável | Default | Descrição |
|----------|---------|-----------|
| `PORT` | `8090` | Porta HTTP |
| `CACHE_TTL_SECONDS` | `30` | Cache de status |
| `PING_TIMEOUT_MS` | `5000` | Timeout do SLP |
| `POLL_INTERVAL_SECONDS` | `60` | Intervalo do histórico |
| `DB_PATH` | `data/mcstats.db` | SQLite |
| `DEFAULT_SERVERS` | — | `host:port` separados por vírgula, registrados no boot |
| `CORS_ORIGINS` | `*` | Origens permitidas |

```bash
# Windows PowerShell
$env:DEFAULT_SERVERS="latismc.lat:25565"; go run ./cmd/server
```

---

## Endpoints

### Saúde e índice

```
GET  /health
GET  /
```

### Status ao vivo

```
GET  /api/v1/status?address=hypixel.net
GET  /api/v1/status?host=hypixel.net&port=25565
GET  /api/v1/status?address=play.example.com:25565&force=true
GET  /api/v1/status?address=mc.hypixel.net&favicon=false
GET  /api/v1/status/{address}          # ex: /api/v1/status/mc.hypixel.net
POST /api/v1/status/batch
```

Query params: `force=true` ignora cache; `favicon=false` omite o base64 do ícone.

**Batch body:**

```json
{
  "addresses": ["hypixel.net", "latismc.lat:25565"]
}
```

**Resposta de status (exemplo):**

```json
{
  "online": true,
  "host": "hypixel.net",
  "port": 25565,
  "address": "hypixel.net:25565",
  "version": "Requires MC 1.8 / 1.21",
  "protocol": 47,
  "players_online": 42103,
  "players_max": 200000,
  "motd": "Hypixel Network ...",
  "latency_ms": 42,
  "queried_at": "2026-07-13T12:00:00Z",
  "cached": false
}
```

### UDP Query

```
GET /api/v1/query/{address}
```

Requer query habilitada no servidor Minecraft.

### Servidores rastreados

```
GET    /api/v1/servers
POST   /api/v1/servers
GET    /api/v1/servers/{id}
DELETE /api/v1/servers/{id}
GET    /api/v1/servers/{id}/status
GET    /api/v1/servers/{id}/history?hours=24&limit=500
GET    /api/v1/servers/{id}/stats?days=7&current=true
```

**Registrar servidor:**

```json
POST /api/v1/servers
{
  "name": "LatisMC",
  "address": "latismc.lat:25565"
}
```

**Query params de período** (`history` / `stats`):

- `from` / `to` — RFC3339
- `hours=N` — últimas N horas
- `days=N` — últimos N dias

---

## Exemplos (curl / PowerShell)

```bash
# Status
curl "http://localhost:8090/api/v1/status?address=hypixel.net"

# Registrar
curl -X POST http://localhost:8090/api/v1/servers \
  -H "Content-Type: application/json" \
  -d "{\"name\":\"LatisMC\",\"address\":\"latismc.lat\"}"

# Estatísticas
curl "http://localhost:8090/api/v1/servers/<id>/stats?days=7"
```

```powershell
Invoke-RestMethod "http://localhost:8090/api/v1/status?address=hypixel.net"
```

---

## Arquitetura

```
cmd/server/          entrypoint HTTP + graceful shutdown
internal/
  config/            env
  mcping/            Server List Ping + UDP Query (protocolo nativo)
  models/            DTOs JSON
  cache/             cache TTL em memória
  store/             SQLite (servidores + histórico)
  services/          status + poller
  handlers/          rotas REST
  middleware/        log, recover, rate limit
```

O **poller** percorre servidores `enabled`, faz SLP forçado e grava pontos no histórico. A cada 6h remove amostras além de `HISTORY_RETENTION_DAYS`.

---

## Docker

```bash
docker build -t mcstats-api .
docker run --rm -p 8090:8090 -v mcstats-data:/app/data \
  -e DEFAULT_SERVERS=latismc.lat:25565 \
  mcstats-api
```

---

## Build / testes

```bash
go test ./...
go build -o mcstats-api ./cmd/server
```

---

## Notas

- Apenas **Java Edition** (protocolo SLP 1.7+). Bedrock usa outro protocolo (RakNet).
- Servidores atrás de proxy (Velocity/Bungee) respondem normalmente se a porta de entrada estiver aberta.
- `force=true` ignora o cache.
- Rate limit default: 120 req/min por IP.
