// Package politeness schedules multi-host crawl traffic: per-host gaps with
// jitter, circuit breaker, activity windows, UA rotation, and host-interleaved
// order. Product-neutral — hosts inject policy via Config.
package politeness

import (
	"math/rand/v2"
	"sort"
	"strings"
	"sync"
	"time"
)

// Config is one host's politeness knobs. Zero values get defaults in NewHost.
type Config struct {
	Host       string
	RPS        float64 // steady-state rate; 0 → MinGapMs only
	MinGapMs   int     // floor between requests; default 500
	JitterPct  int     // ±% on gap; default 30
	WindowStart *time.Duration // seconds from local midnight; nil = always
	WindowEnd   *time.Duration
	UAPool     []string
	// FailuresBeforeOpen trips the circuit; default 3.
	FailuresBeforeOpen int
	// BaseBlock is first 403/429/challenge pause; doubles each repeat. Default 6h.
	BaseBlock time.Duration
}

// State is serializable host health (DB row shape without storage).
type State struct {
	Host                 string
	NextAllowedAt        time.Time
	ConsecutiveFailures  int
	BlockedUntil         time.Time
	BlockReason          string
	LastOKAt             time.Time
	OpenCircuit          bool
}

// Host is a thread-safe per-host limiter + breaker.
type Host struct {
	mu     sync.Mutex
	cfg    Config
	state  State
	uaIdx  int
	rng    *rand.Rand
}

// NewHost builds a limiter. cfg.Host is required.
func NewHost(cfg Config, seed int64) *Host {
	if cfg.MinGapMs <= 0 {
		cfg.MinGapMs = 500
	}
	if cfg.JitterPct <= 0 {
		cfg.JitterPct = 30
	}
	if cfg.JitterPct > 90 {
		cfg.JitterPct = 90
	}
	if cfg.FailuresBeforeOpen <= 0 {
		cfg.FailuresBeforeOpen = 3
	}
	if cfg.BaseBlock <= 0 {
		cfg.BaseBlock = 6 * time.Hour
	}
	cfg.Host = strings.ToLower(strings.TrimSpace(cfg.Host))
	h := &Host{
		cfg: cfg,
		state: State{
			Host:          cfg.Host,
			NextAllowedAt: time.Time{},
		},
		rng: rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15)),
	}
	return h
}

// Snapshot returns a copy of current state.
func (h *Host) Snapshot() State {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state
}

// Load restores state from storage (e.g. after process restart).
func (h *Host) Load(s State) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s.Host = h.cfg.Host
	h.state = s
}

// Wait blocks until the host may be contacted, or ctx/deadline. Returns error
// if still blocked after waiting up to until (caller may pass zero = no extra cap).
func (h *Host) Wait(now time.Time) (wait time.Duration, blocked bool, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.state.BlockedUntil.IsZero() && now.Before(h.state.BlockedUntil) {
		return h.state.BlockedUntil.Sub(now), true, h.state.BlockReason
	}
	if h.state.OpenCircuit {
		return 0, true, "circuit_open"
	}
	if !h.inWindow(now) {
		next := h.nextWindowOpen(now)
		return next.Sub(now), true, "outside_window"
	}
	if !h.state.NextAllowedAt.IsZero() && now.Before(h.state.NextAllowedAt) {
		return h.state.NextAllowedAt.Sub(now), false, ""
	}
	return 0, false, ""
}

// Reserve marks the next gap after a request is about to fire. Call after Wait==0.
func (h *Host) Reserve(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	gap := h.gap()
	h.state.NextAllowedAt = now.Add(gap)
}

// RecordOK clears consecutive failures and circuit.
func (h *Host) RecordOK(now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state.ConsecutiveFailures = 0
	h.state.OpenCircuit = false
	h.state.BlockedUntil = time.Time{}
	h.state.BlockReason = ""
	h.state.LastOKAt = now
}

// RecordFailure increments failures; trips circuit after threshold.
// challenge-class (403/429/challenge) also sets BlockedUntil with doubling base.
func (h *Host) RecordFailure(now time.Time, challenge bool, reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state.ConsecutiveFailures++
	if challenge {
		base := h.cfg.BaseBlock
		// Double for each prior block streak encoded in consecutive challenge failures.
		mult := 1
		if h.state.ConsecutiveFailures > 1 {
			shift := h.state.ConsecutiveFailures - 1
			if shift > 4 {
				shift = 4
			}
			mult = 1 << shift
		}
		until := now.Add(base * time.Duration(mult))
		h.state.BlockedUntil = until
		if reason == "" {
			reason = "challenge"
		}
		h.state.BlockReason = reason
	}
	if h.state.ConsecutiveFailures >= h.cfg.FailuresBeforeOpen {
		h.state.OpenCircuit = true
		if h.state.BlockReason == "" {
			h.state.BlockReason = "circuit_open"
		}
	}
}

// Unblock clears block + circuit (admin action). Keeps next_allowed.
func (h *Host) Unblock() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state.BlockedUntil = time.Time{}
	h.state.BlockReason = ""
	h.state.OpenCircuit = false
	h.state.ConsecutiveFailures = 0
}

// NextUA rotates through the pool; empty pool → "".
func (h *Host) NextUA() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.cfg.UAPool) == 0 {
		return ""
	}
	ua := h.cfg.UAPool[h.uaIdx%len(h.cfg.UAPool)]
	h.uaIdx++
	return ua
}

func (h *Host) gap() time.Duration {
	base := time.Duration(h.cfg.MinGapMs) * time.Millisecond
	if h.cfg.RPS > 0 {
		fromRPS := time.Duration(float64(time.Second) / h.cfg.RPS)
		if fromRPS > base {
			base = fromRPS
		}
	}
	pct := h.cfg.JitterPct
	if pct <= 0 {
		return base
	}
	// ± jitter_pct
	span := float64(base) * float64(pct) / 100
	delta := (h.rng.Float64()*2 - 1) * span
	out := time.Duration(float64(base) + delta)
	if out < time.Millisecond {
		return time.Millisecond
	}
	return out
}

func (h *Host) inWindow(now time.Time) bool {
	if h.cfg.WindowStart == nil || h.cfg.WindowEnd == nil {
		return true
	}
	start := *h.cfg.WindowStart
	end := *h.cfg.WindowEnd
	if start == end {
		return true
	}
	// Local clock of the host process; caller should pass now in desired TZ.
	mid := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	elapsed := now.Sub(mid)
	if start < end {
		return elapsed >= start && elapsed < end
	}
	// wraps midnight
	return elapsed >= start || elapsed < end
}

func (h *Host) nextWindowOpen(now time.Time) time.Time {
	if h.cfg.WindowStart == nil {
		return now
	}
	mid := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	open := mid.Add(*h.cfg.WindowStart)
	if now.Before(open) {
		return open
	}
	return mid.Add(24 * time.Hour).Add(*h.cfg.WindowStart)
}

// Item is one fetch unit tagged by host for interleave.
type Item struct {
	Host string
	Key  string // opaque id (url / product_id)
}

// Interleave shuffles within each host then round-robins hosts so one host
// never gets a long consecutive run. seed makes the order reproducible.
func Interleave(items []Item, seed int64) []Item {
	if len(items) == 0 {
		return nil
	}
	byHost := map[string][]Item{}
	var hosts []string
	for _, it := range items {
		h := strings.ToLower(strings.TrimSpace(it.Host))
		if h == "" {
			h = "_"
		}
		if _, ok := byHost[h]; !ok {
			hosts = append(hosts, h)
		}
		byHost[h] = append(byHost[h], Item{Host: h, Key: it.Key})
	}
	sort.Strings(hosts)
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0xdeadbeef))
	for _, h := range hosts {
		rng.Shuffle(len(byHost[h]), func(i, j int) {
			byHost[h][i], byHost[h][j] = byHost[h][j], byHost[h][i]
		})
	}
	// shuffle host order too (stable for seed)
	rng.Shuffle(len(hosts), func(i, j int) { hosts[i], hosts[j] = hosts[j], hosts[i] })

	out := make([]Item, 0, len(items))
	idx := make(map[string]int, len(hosts))
	for len(out) < len(items) {
		progress := false
		for _, h := range hosts {
			i := idx[h]
			if i >= len(byHost[h]) {
				continue
			}
			out = append(out, byHost[h][i])
			idx[h] = i + 1
			progress = true
		}
		if !progress {
			break
		}
	}
	return out
}

// JitterDuration returns base × (1 ± pct/100). pct default 25 when <=0 and useDefault.
func JitterDuration(base time.Duration, pct int, seed int64) time.Duration {
	if base <= 0 {
		return 0
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 90 {
		pct = 90
	}
	rng := rand.New(rand.NewPCG(uint64(seed), uint64(base)))
	span := float64(base) * float64(pct) / 100
	delta := (rng.Float64()*2 - 1) * span
	out := time.Duration(float64(base) + delta)
	if out < time.Millisecond {
		return time.Millisecond
	}
	return out
}

// TierInterval returns the refresh base for tier 1/2/3 (hot/warm/cold).
// Midpoints of plan ranges: hot 2h, warm 9h, cold 48h.
func TierInterval(tier int) time.Duration {
	switch tier {
	case 1:
		return 2 * time.Hour
	case 3:
		return 48 * time.Hour
	default:
		return 9 * time.Hour
	}
}

// NextDueAt computes next_due_at = now + tierInterval × (1 ± dueJitterPct).
func NextDueAt(now time.Time, tier, dueJitterPct int, seed int64) time.Time {
	if dueJitterPct <= 0 {
		dueJitterPct = 25
	}
	return now.Add(JitterDuration(TierInterval(tier), dueJitterPct, seed))
}

// AdjustTier moves tier on price change or same-price streak.
// priceChanged → up (min 1); same streak ≥5 → down (max 3).
func AdjustTier(tier int, priceChanged bool, samePriceStreak int) int {
	if tier < 1 {
		tier = 2
	}
	if tier > 3 {
		tier = 3
	}
	if priceChanged {
		if tier > 1 {
			return tier - 1
		}
		return 1
	}
	if samePriceStreak >= 5 && tier < 3 {
		return tier + 1
	}
	return tier
}

