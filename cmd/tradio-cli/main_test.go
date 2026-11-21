package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/engine/testutil"
)

func TestParseFlags(t *testing.T) {
	var stderr bytes.Buffer
	opts, err := parseFlags([]string{"-c", "4", "-o", "out", "-limit", "2.5", "https://x.test/a.zip"}, &stderr)
	if err != nil || opts.connections != 4 || opts.directory != "out" || opts.limitMBps != 2.5 || opts.url != "https://x.test/a.zip" {
		t.Fatalf("opts %+v err %v", opts, err)
	}
	if _, err := parseFlags(nil, &stderr); err == nil || !strings.Contains(stderr.String(), "usage") {
		t.Fatal("missing url must fail with usage")
	}
	if _, err := parseFlags([]string{"-c", "x", "u"}, &stderr); err == nil {
		t.Fatal("bad flag must fail")
	}
}

func TestRunDownloadsFile(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 3 << 20, Seed: 9, SupportsRanges: true, SendContentLength: true, ETag: `"e"`, PerConnectionBytesPerSec: 4 << 20})
	dir := t.TempDir()
	var out bytes.Buffer
	if err := run(context.Background(), options{url: srv.FileURL(), directory: dir, connections: 4}, &out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "file"))
	if err != nil || testutil.SHA256(got) != testutil.SHA256(srv.Payload()) {
		t.Fatalf("result mismatch: %v", err)
	}
	if !strings.Contains(out.String(), "saved") {
		t.Fatalf("output %q", out.String())
	}
}

func TestRunReportsFailures(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 10, FailFirstN: 10, FailStatus: 404})
	if err := run(context.Background(), options{url: srv.FileURL(), directory: t.TempDir(), connections: 1}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "http_404") {
		t.Fatalf("err %v", err)
	}
	if err := run(context.Background(), options{url: "ftp://x", directory: t.TempDir(), connections: 1}, &bytes.Buffer{}); err == nil {
		t.Fatal("invalid url must fail")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	slow := testutil.NewServer(t, testutil.Options{Size: 8 << 20, SupportsRanges: true, PerConnectionBytesPerSec: 64 << 10})
	if err := run(ctx, options{url: slow.FileURL(), directory: t.TempDir(), connections: 1}, &bytes.Buffer{}); err == nil {
		t.Fatal("canceled run must fail")
	}
}

func TestProgressLine(t *testing.T) {
	line := progressLine(engine.Snapshot{Status: engine.StatusDownloading, Size: 200, Downloaded: 50, Speed: 2_000_000, ActiveConnections: 3})
	if !strings.Contains(line, "25.0%") || !strings.Contains(line, "2.00 MB/s") {
		t.Fatalf("line %q", line)
	}
	if !strings.Contains(progressLine(engine.Snapshot{Size: -1}), "?") {
		t.Fatal("unknown size")
	}
}
