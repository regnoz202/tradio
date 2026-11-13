package engine

import (
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"sync"
	"syscall"
	"testing"
)

func newStaticServer(t *testing.T, status int, headers map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte{0})
	}))
	t.Cleanup(srv.Close)
	return srv
}

type byteRange struct{ start, end int64 }

type recordingFile struct {
	mu      sync.Mutex
	file    *os.File
	written []byte
	synced  []byte
	writes  []byteRange
	failAt  int64
	total   int64
	syncs   int
}

func (f *recordingFile) WriteAt(p []byte, off int64) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAt > 0 && f.total+int64(len(p)) > f.failAt {
		allowed := max(0, f.failAt-f.total)
		n, _ := f.file.WriteAt(p[:allowed], off)
		f.markLocked(off, int64(n))
		f.total += int64(n)
		return n, &fs.PathError{Op: "write", Path: f.file.Name(), Err: syscall.ENOSPC}
	}
	n, err := f.file.WriteAt(p, off)
	f.markLocked(off, int64(n))
	f.total += int64(n)
	return n, err
}

func (f *recordingFile) markLocked(off, n int64) {
	if n == 0 {
		return
	}
	f.writes = append(f.writes, byteRange{off, off + n})
	if need := off + n; int64(len(f.written)) < need {
		f.written = append(f.written, make([]byte, need-int64(len(f.written)))...)
	}
	for i := off; i < off+n; i++ {
		f.written[i] = 1
	}
}

func (f *recordingFile) Sync() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.syncs++
	f.synced = append(f.synced[:0], f.written...)
	return f.file.Sync()
}

func (f *recordingFile) Close() error               { return f.file.Close() }
func (f *recordingFile) Truncate(size int64) error  { return f.file.Truncate(size) }
func (f *recordingFile) Stat() (fs.FileInfo, error) { return f.file.Stat() }

func (f *recordingFile) syncedCovers(start, end int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := start; i < end; i++ {
		if i >= int64(len(f.synced)) || f.synced[i] == 0 {
			return false
		}
	}
	return true
}

func (f *recordingFile) overlappingWrites() error {
	f.mu.Lock()
	writes := append([]byteRange(nil), f.writes...)
	f.mu.Unlock()
	sort.Slice(writes, func(i, j int) bool { return writes[i].start < writes[j].start })
	for i := 1; i < len(writes); i++ {
		if writes[i].start < writes[i-1].end {
			return fmt.Errorf("write %v overlaps %v", writes[i], writes[i-1])
		}
	}
	return nil
}

func (f *recordingFile) bytesWritten() int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.total
}

type recordingOpener struct {
	mu     sync.Mutex
	failAt int64
	files  []*recordingFile
}

func (o *recordingOpener) wrap(file *os.File) *recordingFile {
	o.mu.Lock()
	defer o.mu.Unlock()
	rf := &recordingFile{file: file, failAt: o.failAt}
	o.files = append(o.files, rf)
	return rf
}

func (o *recordingOpener) CreateExclusive(path string) (WriteAtSyncCloser, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	return o.wrap(f), nil
}

func (o *recordingOpener) OpenExisting(path string) (WriteAtSyncCloser, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	return o.wrap(f), nil
}

func (o *recordingOpener) last() *recordingFile {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.files) == 0 {
		return nil
	}
	return o.files[len(o.files)-1]
}
