package testutil

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type Options struct {
	Size                       int64
	Seed                       uint64
	SupportsRanges             bool
	SendContentLength          bool
	ETag                       string
	LastModified               time.Time
	ContentType                string
	ContentDisposition         string
	PerConnectionBytesPerSec   int64
	MaxConnections             int
	DropAfterBytes             int64
	DropCount                  int
	FailFirstN                 int
	FailStatus                 int
	RetryAfter                 string
	IgnoreRangeReturn200       bool
	WrongContentRangeStartN    int
	SendExtraBytes             int64
	ChangeContentAfterRequests int
	Redirects                  int
	GzipBody                   bool
	StallCount                 int
	StallAfterBytes            int64
	StallFor                   time.Duration
}

type Request struct {
	Method    string
	Path      string
	Range     string
	IfRange   string
	Header    http.Header
	Status    int
	BytesSent int64
}

type Server struct {
	*httptest.Server
	opts         Options
	mu           sync.Mutex
	payload      []byte
	original     []byte
	etag         string
	lastModified time.Time
	requests     []Request
	active       int
	requestCount int
	drops        int
	stalls       int
	wrongStarts  int
	redirectHits int
	changed      bool
}

func (s *Server) RequestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requestCount
}

func (s *Server) RedirectHits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.redirectHits
}

func NewServer(t testing.TB, opts Options) *Server {
	t.Helper()
	if opts.FailStatus == 0 {
		opts.FailStatus = http.StatusServiceUnavailable
	}
	payload := Payload(opts.Size, opts.Seed)
	s := &Server{
		opts:         opts,
		payload:      payload,
		original:     payload,
		etag:         opts.ETag,
		lastModified: opts.LastModified,
	}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	t.Cleanup(s.Close)
	return s
}

func Payload(size int64, seed uint64) []byte {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	data := make([]byte, size)
	for i := int64(0); i+8 <= size; i += 8 {
		v := rng.Uint64()
		for b := int64(0); b < 8; b++ {
			data[i+b] = byte(v >> (8 * b))
		}
	}
	for i := size - size%8; i < size; i++ {
		data[i] = byte(rng.Uint32())
	}
	return data
}

func SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Server) FileURL() string {
	if s.opts.Redirects > 0 {
		return s.URL + "/r/0"
	}
	return s.URL + "/file"
}

func (s *Server) Payload() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.payload
}

func (s *Server) OriginalPayload() []byte { return s.original }

func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) ChangeContent() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.changeContentLocked()
}

func (s *Server) SetIgnoreRangeReturn200(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opts.IgnoreRangeReturn200 = on
}

func (s *Server) SetFailFirstN(n, status int, retryAfter string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opts.FailFirstN = s.requestCount + n
	s.opts.FailStatus = status
	s.opts.RetryAfter = retryAfter
}

func (s *Server) changeContentLocked() {
	if s.changed {
		return
	}
	s.changed = true
	s.payload = Payload(s.opts.Size, s.opts.Seed+1)
	if s.etag != "" {
		s.etag = strings.TrimSuffix(s.etag, `"`) + `-changed"`
	}
	if !s.lastModified.IsZero() {
		s.lastModified = s.lastModified.Add(time.Hour)
	}
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/r/") {
		s.redirect(w, r)
		return
	}
	record := Request{Method: r.Method, Path: r.URL.Path, Range: r.Header.Get("Range"), IfRange: r.Header.Get("If-Range"), Header: r.Header.Clone()}
	plan, release := s.admit(r)
	defer release()
	record.Status = plan.status
	if plan.status != http.StatusOK && plan.status != http.StatusPartialContent {
		s.writeFailure(w, plan)
		s.appendRecord(record)
		return
	}
	s.writeHeaders(w, plan)
	record.BytesSent = s.writeBody(w, r, plan)
	s.appendRecord(record)
}

func (s *Server) redirect(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.redirectHits++
	s.mu.Unlock()
	step, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/r/"))
	next := "/file"
	if step+1 < s.opts.Redirects {
		next = fmt.Sprintf("/r/%d", step+1)
	}
	http.Redirect(w, r, next, http.StatusFound)
}

func (s *Server) appendRecord(record Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, record)
}

type responsePlan struct {
	status       int
	entity       []byte
	start, end   int64
	contentRange string
	etag         string
	lastModified time.Time
	gzip         bool
	extra        int64
	dropAfter    int64
	stallAfter   int64
	retryAfter   string
}

func (s *Server) admit(r *http.Request) (responsePlan, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requestCount++
	s.active++
	release := func() {
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
	}
	if s.opts.ChangeContentAfterRequests > 0 && s.requestCount > s.opts.ChangeContentAfterRequests {
		s.changeContentLocked()
	}
	if s.opts.MaxConnections > 0 && s.active > s.opts.MaxConnections {
		return responsePlan{status: http.StatusServiceUnavailable}, release
	}
	if s.requestCount <= s.opts.FailFirstN {
		return responsePlan{status: s.opts.FailStatus, retryAfter: s.opts.RetryAfter}, release
	}
	return s.planLocked(r), release
}

func (s *Server) planLocked(r *http.Request) responsePlan {
	plan := responsePlan{status: http.StatusOK, etag: s.etag, lastModified: s.lastModified, gzip: s.opts.GzipBody}
	plan.entity = s.payload
	if s.opts.GzipBody {
		plan.entity = Gzip(s.payload)
	}
	plan.end = int64(len(plan.entity)) - 1
	rangeHeader := r.Header.Get("Range")
	if s.opts.SupportsRanges && rangeHeader != "" && s.rangeApplies(r) {
		s.applyRangeLocked(&plan, rangeHeader)
	}
	isProbe := rangeHeader == "bytes=0-0"
	if !isProbe && s.drops < s.opts.DropCount && s.opts.DropAfterBytes > 0 {
		s.drops++
		plan.dropAfter = s.opts.DropAfterBytes
	}
	if !isProbe && s.stalls < s.opts.StallCount {
		s.stalls++
		plan.stallAfter = s.opts.StallAfterBytes
	}
	return plan
}

func (s *Server) rangeApplies(r *http.Request) bool {
	ifRange := r.Header.Get("If-Range")
	if ifRange == "" {
		return true
	}
	if s.opts.IgnoreRangeReturn200 {
		return false
	}
	if strings.HasPrefix(ifRange, `"`) {
		return ifRange == s.etag
	}
	return !s.lastModified.IsZero() && ifRange == s.lastModified.UTC().Format(http.TimeFormat)
}

func (s *Server) applyRangeLocked(plan *responsePlan, header string) {
	total := int64(len(plan.entity))
	start, end, ok := parseRange(header, total)
	if !ok {
		plan.status = http.StatusRequestedRangeNotSatisfiable
		plan.contentRange = fmt.Sprintf("bytes */%d", total)
		return
	}
	plan.status = http.StatusPartialContent
	plan.start, plan.end = start, end
	reportedStart := start
	if s.wrongStarts < s.opts.WrongContentRangeStartN && header != "bytes=0-0" {
		s.wrongStarts++
		reportedStart = start + 1
	}
	plan.contentRange = fmt.Sprintf("bytes %d-%d/%d", reportedStart, end, total)
	plan.extra = s.opts.SendExtraBytes
}

func parseRange(header string, total int64) (int64, int64, bool) {
	spec, found := strings.CutPrefix(header, "bytes=")
	if !found || strings.Contains(spec, ",") {
		return 0, 0, false
	}
	first, last, found := strings.Cut(spec, "-")
	if !found {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil || start >= total {
		return 0, 0, false
	}
	end := total - 1
	if last != "" {
		parsed, err := strconv.ParseInt(last, 10, 64)
		if err != nil || parsed < start {
			return 0, 0, false
		}
		end = min(parsed, total-1)
	}
	return start, end, true
}

func Gzip(data []byte) []byte {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(data)
	_ = zw.Close()
	return buf.Bytes()
}

func (s *Server) writeFailure(w http.ResponseWriter, plan responsePlan) {
	if plan.retryAfter != "" {
		w.Header().Set("Retry-After", plan.retryAfter)
	}
	if plan.contentRange != "" {
		w.Header().Set("Content-Range", plan.contentRange)
	}
	w.WriteHeader(plan.status)
}

func (s *Server) writeHeaders(w http.ResponseWriter, plan responsePlan) {
	h := w.Header()
	if plan.etag != "" {
		h.Set("ETag", plan.etag)
	}
	if !plan.lastModified.IsZero() {
		h.Set("Last-Modified", plan.lastModified.UTC().Format(http.TimeFormat))
	}
	if s.opts.ContentType != "" {
		h.Set("Content-Type", s.opts.ContentType)
	} else {
		h.Set("Content-Type", "application/octet-stream")
	}
	if s.opts.ContentDisposition != "" {
		h.Set("Content-Disposition", s.opts.ContentDisposition)
	}
	if s.opts.SupportsRanges {
		h.Set("Accept-Ranges", "bytes")
	}
	if plan.gzip {
		h.Set("Content-Encoding", "gzip")
	}
	if plan.contentRange != "" {
		h.Set("Content-Range", plan.contentRange)
	}
	length := plan.end - plan.start + 1
	if plan.extra == 0 && (s.opts.SendContentLength || plan.status == http.StatusPartialContent) {
		h.Set("Content-Length", strconv.FormatInt(length, 10))
	}
	w.WriteHeader(plan.status)
}

func (s *Server) writeBody(w http.ResponseWriter, r *http.Request, plan responsePlan) int64 {
	body := plan.entity[plan.start : plan.end+1]
	if plan.extra > 0 {
		body = append(append([]byte(nil), body...), bytes.Repeat([]byte{0xEE}, int(plan.extra))...)
	}
	writer := &bodyWriter{w: w, r: r, plan: plan, rate: s.opts.PerConnectionBytesPerSec, stallFor: s.opts.StallFor, started: time.Now()}
	writer.write(body)
	return writer.sent
}

type bodyWriter struct {
	w        http.ResponseWriter
	r        *http.Request
	plan     responsePlan
	rate     int64
	stallFor time.Duration
	started  time.Time
	sent     int64
	stalled  bool
}

const writeChunk = 16 * 1024

func (b *bodyWriter) write(body []byte) {
	flusher, _ := b.w.(http.Flusher)
	for len(body) > 0 {
		n := min(len(body), writeChunk)
		n = b.limitForFault(n)
		if n == 0 {
			b.fault(flusher)
			if b.r.Context().Err() != nil || b.plan.dropAfter > 0 && b.sent >= b.plan.dropAfter {
				panic(http.ErrAbortHandler)
			}
			continue
		}
		written, err := b.w.Write(body[:n])
		b.sent += int64(written)
		if err != nil {
			return
		}
		body = body[n:]
		b.throttle(flusher)
	}
}

func (b *bodyWriter) limitForFault(n int) int {
	limit := int64(n)
	if b.plan.dropAfter > 0 {
		limit = min(limit, b.plan.dropAfter-b.sent)
	}
	if b.plan.stallAfter > 0 && !b.stalled {
		limit = min(limit, b.plan.stallAfter-b.sent)
	}
	return int(max(0, limit))
}

func (b *bodyWriter) fault(flusher http.Flusher) {
	if flusher != nil {
		flusher.Flush()
	}
	if b.plan.stallAfter > 0 && !b.stalled {
		b.stalled = true
		select {
		case <-time.After(b.stallFor):
		case <-b.r.Context().Done():
		}
	}
}

func (b *bodyWriter) throttle(flusher http.Flusher) {
	if b.rate <= 0 {
		return
	}
	if flusher != nil {
		flusher.Flush()
	}
	expected := time.Duration(float64(b.sent) / float64(b.rate) * float64(time.Second))
	if wait := expected - time.Since(b.started); wait > 0 {
		select {
		case <-time.After(wait):
		case <-b.r.Context().Done():
		}
	}
}
