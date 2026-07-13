package mcping

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// QueryResult is the response from the Minecraft UDP Query protocol
// (enable-query=true in server.properties).
type QueryResult struct {
	MOTD          string
	GameType      string
	Map           string
	PlayersOnline int
	PlayersMax    int
	HostPort      int
	HostIP        string
	GameID        string
	Version       string
	Plugins       string
	PlayerList    []string
}

// Querier performs Minecraft UDP Query (GameSpy4-compatible).
type Querier struct {
	Timeout time.Duration
}

// NewQuerier creates a UDP query client.
func NewQuerier(timeout time.Duration) *Querier {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Querier{Timeout: timeout}
}

// FullQuery runs a full stat query against host:port (UDP query port, often 25565).
func (q *Querier) FullQuery(ctx context.Context, host string, port int) (*QueryResult, error) {
	if port <= 0 {
		port = DefaultPort
	}
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	deadline, ok := ctx.Deadline()
	if !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, q.Timeout)
		defer cancel()
		deadline, _ = ctx.Deadline()
	}

	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}

	conn, err := net.DialUDP("udp", nil, udpAddr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	_ = conn.SetDeadline(deadline)

	// Handshake: FE FD 09 + sessionId
	sessionID := int32(1) & 0x0F0F0F0F
	handshake := []byte{0xFE, 0xFD, 0x09}
	handshake = append(handshake, int32ToBytes(sessionID)...)

	if _, err := conn.Write(handshake); err != nil {
		return nil, err
	}

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	if n < 5 || buf[0] != 0x09 {
		return nil, fmt.Errorf("handshake query inválido")
	}

	// Challenge token is null-terminated ASCII integer after type+session
	tokenStr := string(bytes.TrimRight(buf[5:n], "\x00"))
	token, err := strconv.ParseInt(tokenStr, 10, 32)
	if err != nil {
		return nil, fmt.Errorf("token de desafio inválido")
	}

	// Full stat request: FE FD 00 + session + challenge + 00 00 00 00
	req := []byte{0xFE, 0xFD, 0x00}
	req = append(req, int32ToBytes(sessionID)...)
	req = append(req, int32ToBytes(int32(token))...)
	req = append(req, 0x00, 0x00, 0x00, 0x00)

	if _, err := conn.Write(req); err != nil {
		return nil, err
	}

	n, err = conn.Read(buf)
	if err != nil {
		return nil, err
	}
	if n < 16 || buf[0] != 0x00 {
		return nil, fmt.Errorf("resposta query inválida")
	}

	return parseFullStat(buf[5:n])
}

func int32ToBytes(v int32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(v))
	return b
}

func parseFullStat(data []byte) (*QueryResult, error) {
	// Skip padding "splitnum\x00\x80\x00" (11 bytes) if present
	if len(data) > 11 && string(data[:9]) == "splitnum\x00" {
		data = data[11:]
	}

	result := &QueryResult{}
	kv := map[string]string{}

	// Key-value pairs until double null
	for len(data) > 0 {
		key, rest, ok := readNT(data)
		if !ok {
			break
		}
		data = rest
		if key == "" {
			// empty key marks end of K/V section
			break
		}
		val, rest2, ok := readNT(data)
		if !ok {
			break
		}
		data = rest2
		kv[key] = val
	}

	// Optional player list after "player_\x00\x00"
	if len(data) >= 10 && string(data[:8]) == "player_\x00" {
		data = data[10:] // player_\x00 + \x00
		var players []string
		for len(data) > 0 {
			name, rest, ok := readNT(data)
			if !ok || name == "" {
				break
			}
			players = append(players, name)
			data = rest
		}
		result.PlayerList = players
	}

	result.MOTD = kv["hostname"]
	result.GameType = kv["gametype"]
	result.Map = kv["map"]
	result.HostIP = kv["hostip"]
	result.GameID = kv["game_id"]
	result.Version = kv["version"]
	result.Plugins = kv["plugins"]
	result.PlayersOnline, _ = strconv.Atoi(kv["numplayers"])
	result.PlayersMax, _ = strconv.Atoi(kv["maxplayers"])
	result.HostPort, _ = strconv.Atoi(kv["hostport"])

	return result, nil
}

func readNT(data []byte) (string, []byte, bool) {
	i := bytes.IndexByte(data, 0)
	if i < 0 {
		return "", data, false
	}
	return string(data[:i]), data[i+1:], true
}

// BasicQuery is a lighter query that returns only MOTD-related fields from SLP style.
// Kept for API completeness — FullQuery is preferred when query is enabled.
func (q *Querier) BasicQuery(ctx context.Context, host string, port int) (map[string]string, error) {
	res, err := q.FullQuery(ctx, host, port)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"motd":     res.MOTD,
		"map":      res.Map,
		"version":  res.Version,
		"players":  strconv.Itoa(res.PlayersOnline),
		"max":      strconv.Itoa(res.PlayersMax),
		"plugins":  res.Plugins,
		"players_list": strings.Join(res.PlayerList, ","),
	}, nil
}
