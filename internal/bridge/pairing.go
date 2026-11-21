package bridge

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"

	"github.com/regnoz202/tradio/internal/store"
)

const pairingVersion = 1

type PairingStore struct {
	path  string
	mu    sync.RWMutex
	token string
}

type pairingFile struct {
	Version int    `json:"version"`
	Token   string `json:"token"`
}

func LoadPairing(path string) (*PairingStore, error) {
	p := &PairingStore{path: path}
	data, err := os.ReadFile(path)
	if err == nil {
		var file pairingFile
		if json.Unmarshal(data, &file) == nil && file.Version <= pairingVersion && len(file.Token) >= 32 {
			p.token = file.Token
			return p, nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read pairing file: %w", err)
	}
	if _, err := p.Reset(); err != nil {
		return nil, err
	}
	return p, nil
}

func newToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func (p *PairingStore) Token() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.token
}

func (p *PairingStore) Reset() (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(pairingFile{Version: pairingVersion, Token: token})
	if err != nil {
		return "", fmt.Errorf("encode pairing file: %w", err)
	}
	if err := store.WriteFileAtomic(p.path, data, 0o600); err != nil {
		return "", fmt.Errorf("write pairing file: %w", err)
	}
	p.mu.Lock()
	p.token = token
	p.mu.Unlock()
	return token, nil
}

func (p *PairingStore) Valid(candidate string) bool {
	token := p.Token()
	if token == "" || candidate == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(candidate)) == 1
}
