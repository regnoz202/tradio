package logging

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedaction(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, slog.LevelDebug)
	logger.Info("request",
		"url", "https://cdn.test/files/a.zip?token=SECRET123&sig=abc",
		"Cookie", "session=SECRET123",
		"authorization", "Bearer SECRET123",
		"headers", http.Header{"Cookie": {"SECRET123"}, "Referer": {"https://ref.test/"}},
		"clipboard", "SECRET123",
		"error", fmt.Errorf(`send request: Get "https://cdn.test/x?token=SECRET123": EOF`),
		"note", "see https://cdn.test/y?k=SECRET123 now",
	)
	out := buf.String()
	if strings.Contains(out, "SECRET123") || strings.Contains(out, "sig=abc") {
		t.Fatalf("secret leaked: %s", out)
	}
	if !strings.Contains(out, "cdn.test/files/a.zip") || !strings.Contains(out, "Referer") {
		t.Fatalf("useful context removed: %s", out)
	}
}

func TestRedactURL(t *testing.T) {
	cases := map[string]string{
		"https://h.test/a%20b?q=1#frag": "h.test/a%20b",
		"http://user:pass@h.test/x":     "h.test/x",
		"not a url":                     redacted,
		"::":                            redacted,
	}
	for in, want := range cases {
		if got := RedactURL(in); got != want {
			t.Fatalf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	w, err := NewRotatingWriter(dir)
	if err != nil {
		t.Fatal(err)
	}
	w.maxBytes = 100
	for i := 0; i < 50; i++ {
		if _, err := fmt.Fprintf(w, "line %02d is about thirty bytes\n", i); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal("double close")
	}
	if _, err := w.Write([]byte("x")); err == nil {
		t.Fatal("write after close")
	}
	entries, _ := os.ReadDir(dir)
	names := map[string]bool{}
	for _, e := range entries {
		names[e.Name()] = true
		info, _ := e.Info()
		if info.Size() > 100 {
			t.Fatalf("%s is %d bytes", e.Name(), info.Size())
		}
	}
	for _, want := range []string{"tradio.log", "tradio.log.1", "tradio.log.2", "tradio.log.3"} {
		if !names[want] {
			t.Fatalf("missing %s in %v", want, names)
		}
	}
	if names["tradio.log.4"] {
		t.Fatal("too many backups")
	}
}

func TestRotatingWriterBadDir(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, nil, 0o600)
	if _, err := NewRotatingWriter(filepath.Join(blocker, "logs")); err == nil {
		t.Fatal("expected error")
	}
}
