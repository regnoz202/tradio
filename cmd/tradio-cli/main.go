package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/internal/paths"
)

var version = "dev"

type options struct {
	url         string
	directory   string
	connections int
	limitMBps   float64
}

func main() {
	opts, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, opts, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "tradio-cli:", err)
		os.Exit(1)
	}
}

func parseFlags(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("tradio-cli", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts options
	fs.StringVar(&opts.directory, "o", ".", "destination folder")
	fs.IntVar(&opts.connections, "c", 8, "connections (1-32)")
	fs.Float64Var(&opts.limitMBps, "limit", 0, "speed limit in MB/s (0 = unlimited)")
	fs.Usage = func() { fmt.Fprintln(stderr, "usage: tradio-cli [-o folder] [-c connections] [-limit MB/s] <url>") }
	if err := fs.Parse(args); err != nil {
		return options{}, err
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return options{}, errors.New("expected exactly one url")
	}
	opts.url = fs.Arg(0)
	return opts, nil
}

func run(ctx context.Context, opts options, out io.Writer) error {
	directory, err := filepath.Abs(opts.directory)
	if err != nil {
		return fmt.Errorf("resolve folder: %w", err)
	}
	limits := engine.DefaultLimits()
	limits.MaxConnections = opts.connections
	limits.SpeedLimitBytesPerSec = int64(opts.limitMBps * 1_000_000)
	manager, err := engine.NewManager(engine.Config{Limits: limits, UserAgent: "Tradio/" + version, FreeSpace: paths.FreeSpace})
	if err != nil {
		return fmt.Errorf("start engine: %w", err)
	}
	defer func() { _ = manager.Shutdown(context.Background()) }()
	events, unsubscribe := manager.Subscribe()
	defer unsubscribe()
	id, err := manager.Add(ctx, engine.AddRequest{URL: opts.url, Directory: directory, MaxConnections: opts.connections, StartImmediately: true})
	if err != nil {
		return fmt.Errorf("add download: %w", err)
	}
	return watch(ctx, manager, id, events, out)
}

func watch(ctx context.Context, m *engine.Manager, id engine.DownloadID, events <-chan engine.Event, out io.Writer) error {
	started := time.Now()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = m.Pause(id)
			return errors.New("interrupted; progress was not kept because the CLI has no state store")
		case <-ticker.C:
			if snap, ok := m.Get(id); ok {
				fmt.Fprintln(out, progressLine(snap))
			}
		case e := <-events:
			if e.ID != id {
				continue
			}
			switch e.Kind {
			case engine.EventCompleted:
				fmt.Fprintf(out, "saved %s in %s\n", filepath.Join(e.Download.Directory, e.Download.FileName), time.Since(started).Round(time.Millisecond))
				return nil
			case engine.EventFailed:
				return fmt.Errorf("download failed: %s", e.Download.ErrorCode)
			}
		}
	}
}

func progressLine(s engine.Snapshot) string {
	percent := "?"
	if s.Size > 0 {
		percent = fmt.Sprintf("%.1f%%", float64(s.Downloaded)/float64(s.Size)*100)
	}
	return fmt.Sprintf("%-11s %8s  %10d bytes  %7.2f MB/s  %d connections", s.Status, percent, s.Downloaded, s.Speed/1_000_000, s.ActiveConnections)
}
