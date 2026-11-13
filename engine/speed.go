package engine

import (
	"sync"
	"time"
)

const (
	speedWindow        = 500 * time.Millisecond
	speedAlpha         = 0.3
	minimumSpeedForETA = 1024
)

type SpeedMeter struct {
	mu          sync.Mutex
	windowStart time.Time
	windowBytes int64
	rate        float64
	hasSample   bool
}

func NewSpeedMeter(now time.Time) *SpeedMeter {
	return &SpeedMeter{windowStart: now}
}

func (m *SpeedMeter) Add(n int64, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeWindowsLocked(now)
	m.windowBytes += n
}

func (m *SpeedMeter) Rate(now time.Time) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeWindowsLocked(now)
	return m.rate
}

func (m *SpeedMeter) Reset(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windowStart, m.windowBytes, m.rate, m.hasSample = now, 0, 0, false
}

func (m *SpeedMeter) closeWindowsLocked(now time.Time) {
	elapsed := now.Sub(m.windowStart)
	if elapsed < speedWindow {
		return
	}
	m.addSampleLocked(float64(m.windowBytes) / elapsed.Seconds())
	m.windowBytes = 0
	m.windowStart = now
}

func (m *SpeedMeter) addSampleLocked(sample float64) {
	if !m.hasSample {
		m.rate, m.hasSample = sample, true
		return
	}
	m.rate = speedAlpha*sample + (1-speedAlpha)*m.rate
}

func EstimateETA(remaining int64, bytesPerSecond float64) (time.Duration, bool) {
	if remaining < 0 || bytesPerSecond < minimumSpeedForETA {
		return 0, false
	}
	if remaining == 0 {
		return 0, true
	}
	return time.Duration(float64(remaining) / bytesPerSecond * float64(time.Second)), true
}
