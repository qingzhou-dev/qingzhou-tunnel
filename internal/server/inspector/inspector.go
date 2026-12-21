package inspector

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
)

// Event is pushed over SSE to connected Vue 3 dashboard clients.
type Event struct {
	Type string `json:"type"` // request | tunnel_status
	Data any    `json:"data"`
}

// Inspector captures live request logs in a bounded ring buffer and aggregates
// per-minute traffic metrics flushed asynchronously to SQLite.
type Inspector struct {
	st *store.Store

	mu          sync.RWMutex
	ring        []store.RequestLog
	head        int
	full        bool
	subscribers map[chan Event]struct{}

	metricsMu sync.Mutex
	buckets   map[string]*store.TrafficBucket
}

func New(st *store.Store, capacity int) *Inspector {
	if capacity <= 0 {
		capacity = 500
	}
	return &Inspector{
		st:          st,
		ring:        make([]store.RequestLog, capacity),
		subscribers: make(map[chan Event]struct{}),
		buckets:     make(map[string]*store.TrafficBucket),
	}
}

func (ins *Inspector) RecordRequest(entry store.RequestLog) {
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}

	ins.mu.Lock()
	ins.ring[ins.head] = entry
	ins.head++
	if ins.head >= len(ins.ring) {
		ins.head = 0
		ins.full = true
	}
	ins.mu.Unlock()

	// Aggregate 1-minute bucket.
	minute := entry.Timestamp.UTC().Format("2006-01-02T15:04Z")
	key := minute + "|" + entry.TunnelID + "|" + entry.RuleID
	ins.metricsMu.Lock()
	b := ins.buckets[key]
	if b == nil {
		b = &store.TrafficBucket{
			Minute:   minute,
			TunnelID: entry.TunnelID,
			RuleID:   entry.RuleID,
		}
		ins.buckets[key] = b
	}
	b.Requests++
	b.BytesIn += entry.BytesIn
	b.BytesOut += entry.BytesOut
	if entry.Status >= 400 && entry.Status < 500 {
		b.Errors4xx++
	} else if entry.Status >= 500 {
		b.Errors5xx++
	}
	b.LatencySumMs += entry.LatencyMs
	ins.metricsMu.Unlock()

	ins.broadcast(Event{Type: "request", Data: entry})
}

func (ins *Inspector) PublishTunnelStatus(payload any) {
	ins.broadcast(Event{Type: "tunnel_status", Data: payload})
}

func (ins *Inspector) broadcast(ev Event) {
	ins.mu.RLock()
	defer ins.mu.RUnlock()
	for ch := range ins.subscribers {
		select {
		case ch <- ev:
		default:
			// Drop if a slow browser tab falls behind.
		}
	}
}

func (ins *Inspector) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	ins.mu.Lock()
	ins.subscribers[ch] = struct{}{}
	ins.mu.Unlock()
	return ch, func() {
		ins.mu.Lock()
		delete(ins.subscribers, ch)
		close(ch)
		ins.mu.Unlock()
	}
}

func (ins *Inspector) Recent(limit int, tunnelID, hostname string) []store.RequestLog {
	if limit <= 0 || limit > len(ins.ring) {
		limit = 100
	}
	ins.mu.RLock()
	defer ins.mu.RUnlock()
	total := ins.head
	if ins.full {
		total = len(ins.ring)
	}
	out := make([]store.RequestLog, 0, min(limit, total))
	for i := 0; i < total && len(out) < limit; i++ {
		idx := (ins.head - 1 - i + len(ins.ring)) % len(ins.ring)
		e := ins.ring[idx]
		if tunnelID != "" && e.TunnelID != tunnelID {
			continue
		}
		if hostname != "" && e.Hostname != hostname {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (ins *Inspector) Flush(ctx context.Context) error {
	ins.metricsMu.Lock()
	if len(ins.buckets) == 0 {
		ins.metricsMu.Unlock()
		return nil
	}
	batch := ins.buckets
	ins.buckets = make(map[string]*store.TrafficBucket)
	ins.metricsMu.Unlock()
	return ins.st.RecordTrafficBatch(ctx, batch)
}

func (ins *Inspector) StartFlusher(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = ins.Flush(flushCtx)
			cancel()
			return
		case <-ticker.C:
			_ = ins.Flush(ctx)
		}
	}
}
