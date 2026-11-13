package capture

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"https://x.test/a.zip", "https://x.test/a.zip", true},
		{"HTTPS://x.test/a.zip", "https://x.test/a.zip", true},
		{"  http://x.test/a.zip \n", "http://x.test/a.zip", true},
		{"javascript:alert(1)", "", false},
		{"file:///etc/passwd", "", false},
		{"ftp://x.test/a.zip", "", false},
		{"https://x.test/a.zip https://y.test/b.zip", "", false},
		{"https:///nohost", "", false},
		{"", "", false},
		{"%zz", "", false},
	}
	for _, tc := range cases {
		got, ok := NormalizeURL(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("%q: got %q %v", tc.in, got, ok)
		}
	}
}

func TestParseURLs(t *testing.T) {
	got := ParseURLs("https://a.test/1.zip\r\n\nnot a url\nhttps://a.test/1.zip\n  HTTP://b.test/2.iso  \njavascript:x")
	if len(got) != 2 || got[0] != "https://a.test/1.zip" || got[1] != "http://b.test/2.iso" {
		t.Fatalf("got %v", got)
	}
}

func TestIsDownloadLink(t *testing.T) {
	cases := map[string]bool{
		"https://x.test/file.ZIP":        true,
		"https://x.test/movie.mkv?sig=1": true,
		"https://x.test/my%20setup.exe":  true,
		"https://x.test/page.html":       false,
		"https://x.test/":                false,
		"https://x.test/download":        false,
		"https://x.test/bad%zz.zip":      false,
	}
	for in, want := range cases {
		if got := IsDownloadLink(in, nil); got != want {
			t.Fatalf("%q: got %v", in, got)
		}
	}
	if !IsDownloadLink("https://files.test/get?id=1", []string{"FILES.test"}) {
		t.Fatal("always list")
	}
	if IsDownloadLink("::", nil) {
		t.Fatal("unparsable")
	}
}

type fakeClipboard struct {
	mu   sync.Mutex
	text string
	ok   bool
}

func (c *fakeClipboard) set(text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.text, c.ok = text, true
}

func (c *fakeClipboard) read() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, c.ok
}

func TestWatcherPromptsOncePerURL(t *testing.T) {
	clip := &fakeClipboard{}
	clip.set("https://old.test/already-there.zip")
	enabled := true
	var prompts []string
	w := NewWatcher(clip.read, func() bool { return enabled }, func(u string) { prompts = append(prompts, u) })
	w.prime()
	w.Check()
	if len(prompts) != 0 {
		t.Fatal("clipboard content present at start must not prompt")
	}
	clip.set("https://x.test/a.zip")
	w.Check()
	w.Check()
	clip.set("hello")
	w.Check()
	clip.set("https://x.test/a.zip")
	w.Check()
	clip.set("https://x.test/page.html")
	w.Check()
	enabled = false
	clip.set("https://x.test/b.zip")
	w.Check()
	enabled = true
	w.MarkSeen("https://x.test/c.zip")
	clip.set("https://x.test/c.zip")
	w.Check()
	if len(prompts) != 1 || prompts[0] != "https://x.test/a.zip" {
		t.Fatalf("prompts %v", prompts)
	}
}

func TestWatcherRunStopsOnCancel(t *testing.T) {
	clip := &fakeClipboard{}
	found := make(chan string, 1)
	w := NewWatcher(clip.read, func() bool { return true }, func(u string) { found <- u })
	w.interval = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	time.Sleep(20 * time.Millisecond)
	clip.set("https://x.test/z.7z")
	select {
	case got := <-found:
		if got != "https://x.test/z.7z" {
			t.Fatalf("got %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no prompt")
	}
	cancel()
	<-done
}
