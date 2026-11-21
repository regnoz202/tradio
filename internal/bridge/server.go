package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	FirstPort      = 41733
	LastPort       = 41742
	maxBodyBytes   = 64 << 10
	rateLimitCount = 20
	rateWindow     = 10 * time.Second
	connectedFor   = 2 * time.Minute
)

type Request struct {
	URL       string `json:"url"`
	Referrer  string `json:"referrer"`
	Cookies   string `json:"cookies"`
	UserAgent string `json:"userAgent"`
	FileName  string `json:"fileName"`
	FileSize  int64  `json:"fileSize"`
}

type AddFunc func(Request) (string, error)

type Server struct {
	pairing  *PairingStore
	add      AddFunc
	version  string
	now      func() time.Time
	mu       sync.Mutex
	recent   []time.Time
	lastSeen atomic.Int64
	server   *http.Server
	port     int
}

func NewServer(pairing *PairingStore, add AddFunc, version string) *Server {
	return &Server{pairing: pairing, add: add, version: version, now: time.Now}
}

func (s *Server) Start(preferred int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server != nil {
		return s.port, nil
	}
	listener, port, err := listen(preferred)
	if err != nil {
		return 0, err
	}
	s.server = &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	s.port = port
	go func(srv *http.Server) { _ = srv.Serve(listener) }(s.server)
	return port, nil
}

func listen(preferred int) (net.Listener, int, error) {
	candidates := make([]int, 0, LastPort-FirstPort+2)
	if preferred >= FirstPort && preferred <= LastPort {
		candidates = append(candidates, preferred)
	}
	for port := FirstPort; port <= LastPort; port++ {
		if port != preferred {
			candidates = append(candidates, port)
		}
	}
	var lastErr error
	for _, port := range candidates {
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			return l, port, nil
		}
		lastErr = err
	}
	return nil, 0, fmt.Errorf("no free port between %d and %d: %w", FirstPort, LastPort, lastErr)
}

func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.server
	s.server, s.port = nil, 0
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.server != nil
}

func (s *Server) Connected() bool {
	last := s.lastSeen.Load()
	return last != 0 && s.now().Sub(time.Unix(0, last)) < connectedFor
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/ping", s.handlePing)
	mux.HandleFunc("/v1/downloads", s.handleDownloads)
	return s.withCORS(mux)
}

func allowedOrigin(origin string) bool {
	return strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "moz-extension://")
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && !allowedOrigin(origin) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func bearerToken(r *http.Request) string {
	value, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !found {
		return ""
	}
	return strings.TrimSpace(value)
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	paired := s.pairing.Valid(bearerToken(r))
	if paired {
		s.lastSeen.Store(s.now().UnixNano())
	}
	writeJSON(w, http.StatusOK, map[string]any{"app": "tradio", "version": s.version, "paired": paired})
}

func (s *Server) handleDownloads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !s.allowRequest() {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "too many requests"})
		return
	}
	if !s.pairing.Valid(bearerToken(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid token"})
		return
	}
	req, status, err := decodeRequest(w, r)
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	s.lastSeen.Store(s.now().UnixNano())
	id, err := s.add(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func decodeRequest(w http.ResponseWriter, r *http.Request) (Request, int, error) {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return Request{}, http.StatusUnsupportedMediaType, errors.New("content type must be application/json")
	}
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req Request
	if err := json.NewDecoder(body).Decode(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return Request{}, http.StatusRequestEntityTooLarge, errors.New("body too large")
		}
		return Request{}, http.StatusBadRequest, errors.New("invalid JSON")
	}
	u, err := url.Parse(strings.TrimSpace(req.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Request{}, http.StatusBadRequest, errors.New("only http and https URLs are accepted")
	}
	req.URL = u.String()
	return req, http.StatusOK, nil
}

func (s *Server) allowRequest() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	kept := s.recent[:0]
	for _, t := range s.recent {
		if now.Sub(t) < rateWindow {
			kept = append(kept, t)
		}
	}
	s.recent = kept
	if len(s.recent) >= rateLimitCount {
		return false
	}
	s.recent = append(s.recent, now)
	return true
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
