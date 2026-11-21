package engine

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"time"
)

const (
	MaxConnectionsPerDownload = 32
	MaxConcurrentDownloads    = 10
	maxRedirects              = 10
)

func NewTransport(maxConnsPerHost int) *http.Transport {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		ForceAttemptHTTP2:     false,
		MaxConnsPerHost:       maxConnsPerHost,
		MaxIdleConnsPerHost:   maxConnsPerHost,
		MaxIdleConns:          maxConnsPerHost,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		DisableCompression:    true,
	}
}

func NewHTTPClient() *http.Client {
	return &http.Client{
		Transport:     NewTransport(MaxConnectionsPerDownload * MaxConcurrentDownloads),
		CheckRedirect: limitRedirects,
	}
}

func limitRedirects(_ *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after 10 redirects")
	}
	return nil
}
