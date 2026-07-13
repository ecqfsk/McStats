package mcping

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const DefaultPort = 25565

// ParsedAddress is a resolved host/port pair.
type ParsedAddress struct {
	Host    string
	Port    int
	Address string // host:port
}

// ParseAddress accepts "host", "host:port", or "[ipv6]:port".
func ParseAddress(raw string) (ParsedAddress, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ParsedAddress{}, fmt.Errorf("endereço vazio")
	}

	// Strip scheme if present
	raw = strings.TrimPrefix(raw, "minecraft://")

	host := raw
	port := DefaultPort

	// host:port or [ipv6]:port
	if h, p, err := net.SplitHostPort(raw); err == nil {
		host = h
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return ParsedAddress{}, fmt.Errorf("porta inválida: %s", p)
		}
		port = n
	} else if strings.Count(raw, ":") == 1 && !strings.Contains(raw, "]") {
		// Simple host:port without brackets
		parts := strings.SplitN(raw, ":", 2)
		host = parts[0]
		n, err := strconv.Atoi(parts[1])
		if err != nil || n < 1 || n > 65535 {
			return ParsedAddress{}, fmt.Errorf("porta inválida: %s", parts[1])
		}
		port = n
	} else if strings.Contains(raw, ":") && !strings.HasPrefix(raw, "[") {
		// bare IPv6 without port — leave as host, default port
		host = raw
	}

	host = strings.TrimSpace(host)
	if host == "" {
		return ParsedAddress{}, fmt.Errorf("host vazio")
	}

	// Basic hostname validation
	if strings.ContainsAny(host, " \t\r\n/") {
		return ParsedAddress{}, fmt.Errorf("host inválido")
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	return ParsedAddress{Host: host, Port: port, Address: addr}, nil
}

// FormatAddress returns host:port.
func FormatAddress(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}
