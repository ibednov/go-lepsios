package politeness

import (
	"testing"
	"time"
)

func TestInterleaveAlternatesHosts(t *testing.T) {
	items := []Item{
		{Host: "a.example", Key: "a1"},
		{Host: "a.example", Key: "a2"},
		{Host: "a.example", Key: "a3"},
		{Host: "b.example", Key: "b1"},
		{Host: "b.example", Key: "b2"},
		{Host: "c.example", Key: "c1"},
	}
	out := Interleave(items, 42)
	if len(out) != len(items) {
		t.Fatalf("len=%d", len(out))
	}
	// No host should appear more than once in a row when another host still has work.
	for i := 1; i < len(out); i++ {
		if out[i].Host == out[i-1].Host {
			// allowed only if that host is the only one left with remaining keys —
			// with 3 hosts early consecutive runs must not happen for seed 42.
			// Count remaining distinct hosts after i-1.
			seen := map[string]int{}
			for _, it := range out[i-1:] {
				seen[it.Host]++
			}
			if len(seen) > 1 {
				t.Fatalf("consecutive host %s at %d: %#v", out[i].Host, i, out)
			}
		}
	}
	// reproducible
	out2 := Interleave(items, 42)
	for i := range out {
		if out[i] != out2[i] {
			t.Fatalf("not stable at %d", i)
		}
	}
}

func TestCircuitAndChallengeBlock(t *testing.T) {
	h := NewHost(Config{Host: "shop.example", FailuresBeforeOpen: 3, BaseBlock: time.Hour}, 1)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	h.RecordFailure(now, false, "5xx")
	h.RecordFailure(now, false, "5xx")
	if h.Snapshot().OpenCircuit {
		t.Fatal("circuit early")
	}
	h.RecordFailure(now, false, "5xx")
	if !h.Snapshot().OpenCircuit {
		t.Fatal("circuit should open")
	}
	_, blocked, reason := h.Wait(now)
	if !blocked || reason != "circuit_open" {
		t.Fatalf("wait=%v %s", blocked, reason)
	}
	h.Unblock()
	h.RecordFailure(now, true, "429")
	s := h.Snapshot()
	if s.BlockedUntil.Before(now.Add(time.Hour - time.Second)) {
		t.Fatalf("block too short: %v", s.BlockedUntil)
	}
	if s.BlockReason != "429" {
		t.Fatalf("reason=%s", s.BlockReason)
	}
	h.RecordOK(now)
	if h.Snapshot().OpenCircuit || !h.Snapshot().BlockedUntil.IsZero() {
		t.Fatal("ok should clear")
	}
}

func TestJitterAndTier(t *testing.T) {
	base := 2 * time.Hour
	d := JitterDuration(base, 25, 7)
	if d < time.Duration(float64(base)*0.75) || d > time.Duration(float64(base)*1.25)+time.Second {
		t.Fatalf("jitter out of range: %v", d)
	}
	if AdjustTier(2, true, 0) != 1 {
		t.Fatal("price up")
	}
	if AdjustTier(1, false, 5) != 2 {
		t.Fatal("streak down")
	}
	if AdjustTier(3, false, 5) != 3 {
		t.Fatal("cold floor")
	}
	due := NextDueAt(time.Unix(0, 0).UTC(), 1, 25, 9)
	if due.Before(time.Unix(0, 0).UTC().Add(time.Hour)) {
		t.Fatalf("due too soon %v", due)
	}
}

func TestGapJitterReserve(t *testing.T) {
	h := NewHost(Config{Host: "x", MinGapMs: 1000, JitterPct: 0}, 3)
	now := time.Now().UTC()
	h.Reserve(now)
	wait, blocked, _ := h.Wait(now.Add(100 * time.Millisecond))
	if blocked {
		t.Fatal("not blocked")
	}
	if wait < 800*time.Millisecond {
		t.Fatalf("wait=%v", wait)
	}
	ua := NewHost(Config{Host: "y", UAPool: []string{"A", "B"}}, 1)
	if ua.NextUA() != "A" || ua.NextUA() != "B" || ua.NextUA() != "A" {
		t.Fatal("ua rotate")
	}
}
