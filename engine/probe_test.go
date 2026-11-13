package engine

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine/clock"
	"github.com/regnoz202/tradio/engine/testutil"
)

func testRequester() requester {
	return requester{client: NewHTTPClient(), userAgent: "Tradio/test", clock: clock.Real()}
}

func TestProbeRangeSupported(t *testing.T) {
	opts := rangedOptions(5000, 1)
	opts.ContentDisposition = `attachment; filename="report.pdf"`
	srv := testutil.NewServer(t, opts)
	got, err := testRequester().probeOnce(context.Background(), srv.FileURL(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Size != 5000 || !got.AcceptRanges || got.ETag != `"v1"` || got.FileName != "report.pdf" || got.LastModified == "" {
		t.Fatalf("probe %+v", got)
	}
	if ua := srv.Requests()[0].Header.Get("User-Agent"); ua != "Tradio/test" {
		t.Fatalf("user agent %q", ua)
	}
}

func TestProbeWithoutRangesDoesNotReadBody(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 64 << 20, Seed: 2, SendContentLength: true, PerConnectionBytesPerSec: 8 << 20})
	got, err := testRequester().probeOnce(context.Background(), srv.FileURL(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.AcceptRanges || got.Size != 64<<20 {
		t.Fatalf("probe %+v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(srv.Requests()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if sent := srv.Requests()[0].BytesSent; sent > 64<<10 {
		t.Fatalf("server sent %d bytes during probe", sent)
	}
}

func TestProbeRetriesWithoutRangeOn416(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 0, SupportsRanges: true, SendContentLength: true})
	got, err := testRequester().probeOnce(context.Background(), srv.FileURL(), nil, true)
	if err != nil {
		t.Fatal(err)
	}
	requests := srv.Requests()
	if len(requests) != 2 || requests[0].Range == "" || requests[1].Range != "" {
		t.Fatalf("requests %+v", requests)
	}
	if got.Size != 0 || got.AcceptRanges {
		t.Fatalf("probe %+v", got)
	}
}

func TestProbeUnknownTotalMeansNoRanges(t *testing.T) {
	srv := newStaticServer(t, http.StatusPartialContent, map[string]string{"Content-Range": "bytes 0-0/*"})
	got, err := testRequester().probeOnce(context.Background(), srv.URL, nil, true)
	if err != nil || got.AcceptRanges || got.Size != -1 {
		t.Fatalf("probe %+v err %v", got, err)
	}
	bad := newStaticServer(t, http.StatusPartialContent, map[string]string{"Content-Range": "garbage"})
	if _, err := testRequester().probeOnce(context.Background(), bad.URL, nil, true); !IsRetryable(err) {
		t.Fatalf("malformed Content-Range should be retryable: %v", err)
	}
}

func TestRedirectChainUsesFinalURL(t *testing.T) {
	opts := rangedOptions(4<<20, 3)
	opts.Redirects = 3
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s", snap.Status)
	}
	if srv.RedirectHits() != 3 {
		t.Fatalf("redirects followed %d times, want only during probe", srv.RedirectHits())
	}
	for _, r := range srv.Requests() {
		if r.Path != "/file" {
			t.Fatalf("request to %s", r.Path)
		}
	}
}

func TestTooManyRedirectsFails(t *testing.T) {
	opts := rangedOptions(10, 3)
	opts.Redirects = 12
	srv := testutil.NewServer(t, opts)
	_, err := testRequester().probeOnce(context.Background(), srv.FileURL(), nil, true)
	if err == nil || IsRetryable(err) {
		t.Fatalf("expected permanent error, got %v", err)
	}
}

func TestWeakETagUsesLastModifiedForIfRange(t *testing.T) {
	opts := rangedOptions(4<<20, 4)
	opts.ETag = `W/"weak"`
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	waitStatus(t, h.m, id, StatusCompleted)
	lastModified := opts.LastModified.UTC().Format(http.TimeFormat)
	sawSegment := false
	for _, r := range srv.Requests() {
		if r.Range == "bytes=0-0" {
			continue
		}
		sawSegment = true
		if r.IfRange != lastModified {
			t.Fatalf("If-Range %q, want %q", r.IfRange, lastModified)
		}
	}
	if !sawSegment {
		t.Fatal("no segment requests")
	}
}

func TestClientErrorsAreNotRetried(t *testing.T) {
	for _, status := range []int{401, 403, 404, 410} {
		srv := testutil.NewServer(t, testutil.Options{Size: 10, FailFirstN: 100, FailStatus: status})
		h := newHarness(t)
		id := h.add(srv.FileURL(), 2)
		snap := waitStatus(t, h.m, id, StatusFailed)
		if want := CodeHTTPPrefix + Code(strconv.Itoa(status)); snap.ErrorCode != want {
			t.Fatalf("status %d: code %s", status, snap.ErrorCode)
		}
		if n := len(srv.Requests()); n != 1 {
			t.Fatalf("status %d: %d requests", status, n)
		}
	}
}

func TestParseContentRange(t *testing.T) {
	cases := []struct {
		in                string
		start, end, total int64
		ok                bool
	}{
		{"bytes 0-0/10", 0, 0, 10, true},
		{"bytes 5-9/*", 5, 9, -1, true},
		{"bytes 5-9/9", 0, 0, 0, false},
		{"bytes 9-5/10", 0, 0, 0, false},
		{"items 0-1/2", 0, 0, 0, false},
		{"bytes 0-1", 0, 0, 0, false},
		{"bytes x-1/2", 0, 0, 0, false},
		{"bytes 01/2", 0, 0, 0, false},
	}
	for _, tc := range cases {
		s, e, total, err := parseContentRange(tc.in)
		if (err == nil) != tc.ok || (tc.ok && (s != tc.start || e != tc.end || total != tc.total)) {
			t.Fatalf("%q: %d %d %d %v", tc.in, s, e, total, err)
		}
	}
}

func TestStrongETag(t *testing.T) {
	if strongETag(`W/"x"`) != "" || strongETag(`"x"`) != `"x"` || strongETag("x") != "" {
		t.Fatal("strong etag filter")
	}
}

func TestManagerProbeValidatesURL(t *testing.T) {
	h := newHarness(t)
	for _, raw := range []string{"ftp://x/y", "javascript:alert(1)", "file:///etc/passwd", "http://", "::"} {
		if _, err := h.m.Probe(context.Background(), raw, nil); CodeOf(err) != CodeInvalidURL {
			t.Fatalf("%q: %v", raw, err)
		}
		if _, err := h.m.Add(context.Background(), AddRequest{URL: raw}); CodeOf(err) != CodeInvalidURL {
			t.Fatalf("add %q: %v", raw, err)
		}
	}
	srv := testutil.NewServer(t, rangedOptions(100, 5))
	got, err := h.m.Probe(context.Background(), "  "+srv.FileURL()+" ", nil)
	if err != nil || got.Size != 100 {
		t.Fatalf("probe %+v %v", got, err)
	}
}
