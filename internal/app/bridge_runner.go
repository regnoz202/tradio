package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/regnoz202/tradio/internal/bridge"
	"github.com/regnoz202/tradio/internal/settings"
)

type BridgeRunner struct {
	core    *Core
	pairing *bridge.PairingStore
	server  *bridge.Server
	mu      sync.Mutex
}

func StartBridge(core *Core, pairingPath string) (*BridgeRunner, error) {
	pairing, err := bridge.LoadPairing(pairingPath)
	if err != nil {
		return nil, fmt.Errorf("load pairing token: %w", err)
	}
	return newBridgeRunner(core, pairing), nil
}

func newBridgeRunner(core *Core, pairing *bridge.PairingStore) *BridgeRunner {
	r := &BridgeRunner{core: core, pairing: pairing}
	r.server = bridge.NewServer(pairing, r.add, core.version)
	return r
}

func (r *BridgeRunner) add(req bridge.Request) (string, error) {
	if existing := r.core.findActive(req.URL); existing != "" {
		r.core.platform.Emit(EventFocusDownload, existing)
		return existing, nil
	}
	headers := http.Header{}
	if req.Cookies != "" {
		headers.Set("Cookie", req.Cookies)
	}
	if req.Referrer != "" {
		headers.Set("Referer", req.Referrer)
	}
	if req.UserAgent != "" {
		headers.Set("User-Agent", req.UserAgent)
	}
	results := r.core.addURLsWithName(req.URL, req.FileName, headers)
	if results.ErrorCode != "" {
		return "", errors.New(results.ErrorCode)
	}
	if r.core.settings.Get().FocusOnCapture {
		r.core.platform.ShowWindow()
	}
	return results.ID, nil
}

func (r *BridgeRunner) Apply(s settings.Settings) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !s.ExtensionEnabled {
		ctx, cancel := ShutdownContext()
		defer cancel()
		_ = r.server.Stop(ctx)
		return
	}
	port, err := r.server.Start(s.ExtensionPort)
	if err != nil {
		r.core.logger.Warn("start extension endpoint", "error", err)
		return
	}
	if port != s.ExtensionPort {
		s.ExtensionPort = port
		go func() {
			if _, err := r.core.applySettings(s); err != nil {
				r.core.logger.Warn("save extension port", "error", err)
			}
		}()
	}
}

func (r *BridgeRunner) Stop(ctx context.Context) {
	if r == nil {
		return
	}
	_ = r.server.Stop(ctx)
}

func (r *BridgeRunner) Token() string { return r.pairing.Token() }

func (r *BridgeRunner) Reset() (string, error) { return r.pairing.Reset() }

func (r *BridgeRunner) Connected() bool { return r.server.Connected() }
