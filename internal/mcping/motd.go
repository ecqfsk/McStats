package mcping

import (
	"encoding/json"
	"strings"
)

// ParseMOTD extracts a plain-text MOTD from the description field,
// which can be a string, a chat component object, or an array of components.
func ParseMOTD(raw json.RawMessage) (plain, original string) {
	if len(raw) == 0 {
		return "", ""
	}
	original = string(raw)

	// Plain string
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return stripColorCodes(s), s
	}

	// Chat component object or array
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return original, original
	}
	plain = stripColorCodes(extractText(v))
	return plain, original
}

func extractText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var b strings.Builder
		for _, item := range t {
			b.WriteString(extractText(item))
		}
		return b.String()
	case map[string]any:
		var b strings.Builder
		if text, ok := t["text"].(string); ok {
			b.WriteString(text)
		}
		if extra, ok := t["extra"]; ok {
			b.WriteString(extractText(extra))
		}
		// translate with with[] — rare in MOTDs; ignore for plain text
		return b.String()
	default:
		return ""
	}
}

// stripColorCodes removes § and & color/formatting codes from MOTD text.
func stripColorCodes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if (runes[i] == '§' || runes[i] == '&') && i+1 < len(runes) {
			// skip code char
			i++
			continue
		}
		b.WriteRune(runes[i])
	}
	return strings.TrimSpace(b.String())
}
