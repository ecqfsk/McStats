package mcping

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/mcstats/api/internal/models"
)

// Protocol versions commonly used for handshake. -1 lets many proxies/servers
// still respond with status; 47 is 1.8-era fallback if needed.
const (
	ProtocolLatest = 767 // 1.21.x
	ProtocolNeg    = -1
)

// statusJSON matches the Server List Ping JSON payload (subset).
type statusJSON struct {
	Version struct {
		Name     string `json:"name"`
		Protocol int    `json:"protocol"`
	} `json:"version"`
	Players struct {
		Max    int `json:"max"`
		Online int `json:"online"`
		Sample []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"sample"`
	} `json:"players"`
	Description        json.RawMessage `json:"description"`
	Favicon            string          `json:"favicon"`
	EnforcesSecureChat *bool           `json:"enforcesSecureChat"`
}

// Pinger performs Minecraft Server List Ping (SLP) over TCP.
type Pinger struct {
	Timeout         time.Duration
	ProtocolVersion int32
	DoLatencyPing   bool
}

// NewPinger creates a Pinger with sensible defaults.
func NewPinger(timeout time.Duration) *Pinger {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Pinger{
		Timeout:         timeout,
		ProtocolVersion: ProtocolLatest,
		DoLatencyPing:   true,
	}
}

// Ping queries a Minecraft Java edition server and returns its status.
func (p *Pinger) Ping(ctx context.Context, address string) (*models.ServerStatus, error) {
	parsed, err := ParseAddress(address)
	if err != nil {
		return nil, err
	}
	return p.PingHost(ctx, parsed.Host, parsed.Port)
}

// PingHost queries host:port.
func (p *Pinger) PingHost(ctx context.Context, host string, port int) (*models.ServerStatus, error) {
	if port <= 0 {
		port = DefaultPort
	}
	addr := FormatAddress(host, port)
	result := &models.ServerStatus{
		Online:  false,
		Host:    host,
		Port:    port,
		Address: addr,
		QueriedAt: time.Now().UTC(),
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, p.Timeout)
		defer cancel()
		deadline, _ = ctx.Deadline()
	}

	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		result.Error = "servidor offline ou inacessível"
		return result, nil
	}
	defer conn.Close()

	_ = conn.SetDeadline(deadline)

	// Resolve IP for response metadata
	if tcpAddr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		result.IP = tcpAddr.IP.String()
	}

	start := time.Now()

	// Handshake (next state = 1 status)
	if err := p.writeHandshake(conn, host, uint16(port)); err != nil {
		result.Error = "falha no handshake"
		return result, nil
	}

	// Status request
	if err := p.writeStatusRequest(conn); err != nil {
		result.Error = "falha ao pedir status"
		return result, nil
	}

	payload, err := ReadPacket(conn)
	if err != nil {
		result.Error = "falha ao ler resposta"
		return result, nil
	}

	r := bytes.NewReader(payload)
	packetID, err := ReadVarInt(r)
	if err != nil || packetID != 0x00 {
		result.Error = "resposta de status inválida"
		return result, nil
	}

	jsonStr, err := ReadString(r)
	if err != nil {
		result.Error = "JSON de status inválido"
		return result, nil
	}

	var status statusJSON
	if err := json.Unmarshal([]byte(jsonStr), &status); err != nil {
		result.Error = "falha ao parsear JSON de status"
		return result, nil
	}

	motd, motdRaw := ParseMOTD(status.Description)

	result.Online = true
	result.Version = status.Version.Name
	result.Protocol = status.Version.Protocol
	result.PlayersOnline = status.Players.Online
	result.PlayersMax = status.Players.Max
	result.MOTD = motd
	result.MOTDRaw = motdRaw
	result.Favicon = status.Favicon
	result.SecureChat = status.EnforcesSecureChat

	if len(status.Players.Sample) > 0 {
		samples := make([]models.PlayerSample, 0, len(status.Players.Sample))
		for _, s := range status.Players.Sample {
			samples = append(samples, models.PlayerSample{Name: s.Name, ID: s.ID})
		}
		result.PlayersSample = samples
	}

	// Optional latency via ping/pong
	if p.DoLatencyPing {
		lat, err := p.measureLatency(conn)
		if err == nil {
			result.LatencyMs = &lat
		} else {
			// Fallback: time until status response
			ms := time.Since(start).Milliseconds()
			result.LatencyMs = &ms
		}
	} else {
		ms := time.Since(start).Milliseconds()
		result.LatencyMs = &ms
	}

	return result, nil
}

func (p *Pinger) writeHandshake(w io.Writer, host string, port uint16) error {
	var body bytes.Buffer
	_ = WriteVarInt(&body, 0x00) // packet id
	_ = WriteVarInt(&body, p.ProtocolVersion)
	_ = WriteString(&body, host)
	_ = WriteUShort(&body, port)
	_ = WriteVarInt(&body, 1) // next state: status
	return WritePacket(w, body.Bytes())
}

func (p *Pinger) writeStatusRequest(w io.Writer) error {
	var body bytes.Buffer
	_ = WriteVarInt(&body, 0x00)
	return WritePacket(w, body.Bytes())
}

func (p *Pinger) measureLatency(conn net.Conn) (int64, error) {
	payload := uint64(time.Now().UnixMilli())

	var body bytes.Buffer
	_ = WriteVarInt(&body, 0x01) // ping packet id
	var num [8]byte
	binary.BigEndian.PutUint64(num[:], payload)
	body.Write(num[:])

	start := time.Now()
	if err := WritePacket(conn, body.Bytes()); err != nil {
		return 0, err
	}

	raw, err := ReadPacket(conn)
	if err != nil {
		return 0, err
	}
	lat := time.Since(start).Milliseconds()

	r := bytes.NewReader(raw)
	id, err := ReadVarInt(r)
	if err != nil || id != 0x01 {
		return lat, fmt.Errorf("pong inválido")
	}
	return lat, nil
}
