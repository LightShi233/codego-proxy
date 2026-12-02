package server

import (
	"sync"
	"time"
)

// LogEntry is one proxied request as shown in the dashboard.
type LogEntry struct {
	At      time.Time `json:"at"`
	Model   string    `json:"model"`
	Session string    `json:"session"`
	Status  int       `json:"status"`
	Stream  bool      `json:"stream"`
	Error   string    `json:"error,omitempty"`
}

// LogRing keeps the most recent N entries in memory for the dashboard.
type LogRing struct {
	mu      sync.Mutex
	entries []LogEntry
	max     int
}

// NewLogRing returns a ring holding up to max entries.
func NewLogRing(max int) *LogRing {
	if max <= 0 {
		max = 128
	}
	return &LogRing{entries: make([]LogEntry, 0, max), max: max}
}

// Add appends an entry, dropping the oldest when full.
func (r *LogRing) Add(entry LogEntry) {
	if entry.At.IsZero() {
		entry.At = time.Now()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.entries) >= r.max {
		r.entries = r.entries[1:]
	}
	r.entries = append(r.entries, entry)
}

// Recent returns the newest-first snapshot.
func (r *LogRing) Recent() []LogEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]LogEntry, len(r.entries))
	for i, e := range r.entries {
		out[len(r.entries)-1-i] = e
	}
	return out
}
