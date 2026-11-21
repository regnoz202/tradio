package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu    sync.Mutex
	calls []Request
	err   error
}

func (r *recorder) add(req Request) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return "", r.err
	}
	r.calls = append(r.calls, req)
	return "id-" + strconv.Itoa(len(r.calls)), nil
}

func newTestServer(t *testing.T) (*Server, *recorder, string) {
	t.Helper()
	pairing, err := LoadPairing(filepath.Join(t.TempDir(), "pairing.json"))
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	return NewServer(pairing, rec.add, "1.2.3"), rec, pairing.Token()
}

func post(t *testing.T, h http.Handler, token, origin, contentType string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/downloads", bytes.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func validBody() []byte {
	body, _ := json.Marshal(Request{URL: "https://files.test/a.zip", Referrer: "https://files.test/", Cookies: "a=b", UserAgent: "UA", FileName: "a.zip", FileSize: 10})
	return body
}

const extensionOrigin = "chrome-extension://abcdef"

func TestDownloadsEndpointSecurity(t *testing.T) {
	srv, rec, token := newTestServer(t)
	h := srv.Handler()
	cases := []struct {
		name, token, origin, contentType string
		body                             []byte
		want                             int
	}{
		{"no token", "", extensionOrigin, "application/json", validBody(), http.StatusUnauthorized},
		{"wrong token", "nope", extensionOrigin, "application/json", validBody(), http.StatusUnauthorized},
		{"web page origin", token, "https://evil.test", "application/json", validBody(), http.StatusForbidden},
		{"wrong content type", token, extensionOrigin, "text/plain", validBody(), http.StatusUnsupportedMediaType},
		{"too large", token, extensionOrigin, "application/json", append([]byte(`{"url":"`), bytes.Repeat([]byte("a"), 70<<10)...), http.StatusRequestEntityTooLarge},
		{"bad json", token, extensionOrigin, "application/json", []byte("{"), http.StatusBadRequest},
		{"file url", token, extensionOrigin, "application/json", []byte(`{"url":"file:///etc/passwd"}`), http.StatusBadRequest},
		{"javascript url", token, "moz-extension://x", "application/json", []byte(`{"url":"javascript:alert(1)"}`), http.StatusBadRequest},
		{"valid", token, extensionOrigin, "application/json; charset=utf-8", validBody(), http.StatusCreated},
		{"valid without origin", token, "", "application/json", validBody(), http.StatusCreated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := post(t, h, tc.token, tc.origin, tc.contentType, tc.body)
			if w.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", w.Code, tc.want, w.Body.String())
			}
		})
	}
	if len(rec.calls) != 2 || rec.calls[0].Cookies != "a=b" || rec.calls[0].UserAgent != "UA" || rec.calls[0].Referrer == "" {
		t.Fatalf("calls %+v", rec.calls)
	}
}

func TestCORSAndPing(t *testing.T) {
	srv, _, token := newTestServer(t)
	h := srv.Handler()
	req := httptest.NewRequest(http.MethodOptions, "/v1/downloads", nil)
	req.Header.Set("Origin", extensionOrigin)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != extensionOrigin {
		t.Fatalf("preflight %d %v", w.Code, w.Header())
	}
	ping := func(auth string) map[string]any {
		req := httptest.NewRequest(http.MethodGet, "/v1/ping", nil)
		req.Header.Set("Origin", extensionOrigin)
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var body map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if strings.Contains(w.Body.String(), token) {
			t.Fatal("ping revealed the token")
		}
		return body
	}
	if body := ping(""); body["paired"] != false || body["app"] != "tradio" || body["version"] != "1.2.3" {
		t.Fatalf("ping %v", body)
	}
	if srv.Connected() {
		t.Fatal("connected before pairing")
	}
	if body := ping(token); body["paired"] != true {
		t.Fatalf("paired ping %v", body)
	}
	if !srv.Connected() {
		t.Fatal("not connected after paired ping")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/ping", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal("ping method")
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/downloads", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal("downloads method")
	}
}

func TestRateLimit(t *testing.T) {
	srv, _, token := newTestServer(t)
	now := time.Unix(1000, 0)
	srv.now = func() time.Time { return now }
	h := srv.Handler()
	for i := 0; i < rateLimitCount; i++ {
		if w := post(t, h, token, extensionOrigin, "application/json", validBody()); w.Code != http.StatusCreated {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	if w := post(t, h, token, extensionOrigin, "application/json", validBody()); w.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", w.Code)
	}
	now = now.Add(rateWindow)
	if w := post(t, h, token, extensionOrigin, "application/json", validBody()); w.Code != http.StatusCreated {
		t.Fatalf("after window: %d", w.Code)
	}
}

func TestAddErrorReturnsBadRequest(t *testing.T) {
	srv, rec, token := newTestServer(t)
	rec.err = errors.New("invalid_url")
	if w := post(t, srv.Handler(), token, extensionOrigin, "application/json", validBody()); w.Code != http.StatusBadRequest {
		t.Fatalf("status %d", w.Code)
	}
}

func TestPairingPersistsAndResets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pairing.json")
	p, err := LoadPairing(path)
	if err != nil {
		t.Fatal(err)
	}
	first := p.Token()
	if len(first) < 40 || !p.Valid(first) || p.Valid("") || p.Valid(first+"x") {
		t.Fatal("token validation")
	}
	again, _ := LoadPairing(path)
	if again.Token() != first {
		t.Fatal("token not persisted")
	}
	second, err := p.Reset()
	if err != nil || second == first || p.Valid(first) {
		t.Fatal("reset must invalidate the old token immediately")
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", info.Mode())
		}
	}
	_ = os.WriteFile(path, []byte("garbage"), 0o600)
	if regenerated, err := LoadPairing(path); err != nil || regenerated.Token() == "" {
		t.Fatal("corrupt pairing file should regenerate")
	}
	if _, err := LoadPairing(t.TempDir()); err == nil {
		t.Fatal("directory as pairing file must fail")
	}
}

func TestServerBindsLoopbackAndFallsBack(t *testing.T) {
	srv, _, _ := newTestServer(t)
	blocker, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(FirstPort))
	busy := err == nil
	if busy {
		defer blocker.Close()
	}
	port, err := srv.Start(0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = srv.Stop(context.Background()) }()
	if port < FirstPort || port > LastPort || (busy && port == FirstPort) {
		t.Fatalf("port %d", port)
	}
	if again, _ := srv.Start(0); again != port || !srv.Running() {
		t.Fatal("second start should reuse the server")
	}
	resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/v1/ping")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if addrs, _ := net.InterfaceAddrs(); len(addrs) > 0 {
		for _, a := range addrs {
			ip, _, _ := net.ParseCIDR(a.String())
			if ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)), 300*time.Millisecond)
			if err == nil {
				conn.Close()
				t.Fatalf("server reachable on %s", ip)
			}
		}
	}
	if err := srv.Stop(context.Background()); err != nil || srv.Running() {
		t.Fatal("stop")
	}
	if err := srv.Stop(context.Background()); err != nil {
		t.Fatal("double stop")
	}
}
