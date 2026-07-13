package mcping

import "testing"

func TestParseAddress(t *testing.T) {
	tests := []struct {
		in       string
		wantHost string
		wantPort int
		ok       bool
	}{
		{"hypixel.net", "hypixel.net", 25565, true},
		{"hypixel.net:25565", "hypixel.net", 25565, true},
		{"mc.example.com:25566", "mc.example.com", 25566, true},
		{"127.0.0.1:25565", "127.0.0.1", 25565, true},
		{"", "", 0, false},
		{"host:99999", "", 0, false},
		{"host:abc", "", 0, false},
		{"minecraft://play.server.com:25565", "play.server.com", 25565, true},
	}

	for _, tc := range tests {
		got, err := ParseAddress(tc.in)
		if tc.ok && err != nil {
			t.Errorf("ParseAddress(%q) unexpected err: %v", tc.in, err)
			continue
		}
		if !tc.ok && err == nil {
			t.Errorf("ParseAddress(%q) expected error", tc.in)
			continue
		}
		if !tc.ok {
			continue
		}
		if got.Host != tc.wantHost || got.Port != tc.wantPort {
			t.Errorf("ParseAddress(%q) = %s:%d, want %s:%d", tc.in, got.Host, got.Port, tc.wantHost, tc.wantPort)
		}
	}
}

func TestParseMOTD(t *testing.T) {
	plain, _ := ParseMOTD([]byte(`"§aHello §bWorld"`))
	if plain != "Hello World" {
		t.Errorf("string MOTD = %q", plain)
	}

	plain, _ = ParseMOTD([]byte(`{"text":"A ","extra":[{"text":"B","color":"red"}]}`))
	if plain != "A B" {
		t.Errorf("component MOTD = %q", plain)
	}
}

func TestVarInt(t *testing.T) {
	values := []int32{0, 1, 127, 128, 255, 300, -1, 2147483647}
	for _, v := range values {
		var buf []byte
		// write into slice via bytes.Buffer pattern
		w := &sliceWriter{}
		if err := WriteVarInt(w, v); err != nil {
			t.Fatal(err)
		}
		buf = w.b
		r := &sliceReader{b: buf}
		got, err := ReadVarInt(r)
		if err != nil {
			t.Fatalf("ReadVarInt(%d): %v", v, err)
		}
		if got != v {
			t.Errorf("VarInt roundtrip %d -> %d", v, got)
		}
	}
}

type sliceWriter struct{ b []byte }

func (w *sliceWriter) Write(p []byte) (int, error) {
	w.b = append(w.b, p...)
	return len(p), nil
}

type sliceReader struct {
	b []byte
	i int
}

func (r *sliceReader) Read(p []byte) (int, error) {
	if r.i >= len(r.b) {
		return 0, errEOF
	}
	n := copy(p, r.b[r.i:])
	r.i += n
	return n, nil
}

var errEOF = eofError{}

type eofError struct{}

func (eofError) Error() string { return "EOF" }
