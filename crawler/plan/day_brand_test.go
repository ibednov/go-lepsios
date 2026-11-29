package plan_test

import (
	"testing"
	"time"

	"github.com/ibednov/go-lepsios/crawler/plan"
)

func TestIsBrandExhausted(t *testing.T) {
	if !plan.IsBrandExhausted(plan.BrandCounters{}) {
		t.Fatal("zero counters should exhaust")
	}
	if plan.IsBrandExhausted(plan.BrandCounters{NewCandidates: 1}) {
		t.Fatal("new candidates block exhaust")
	}
	if plan.IsBrandExhausted(plan.BrandCounters{PendingClusters: 2}) {
		t.Fatal("pending clusters block exhaust")
	}
	if plan.IsBrandExhausted(plan.BrandCounters{PendingDiscovery: 1}) {
		t.Fatal("pending discovery block exhaust")
	}
	if plan.IsBrandExhausted(plan.BrandCounters{PendingResolve: 1}) {
		t.Fatal("pending resolve block exhaust")
	}
}

func TestPickNextBrand_YandexToDreame(t *testing.T) {
	// Acceptance: Яндекс closed → Dreame starts same day.
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	cands := []plan.Brand{
		{ID: "apple", Name: "Apple", Priority: 1, Weight: 300, Enabled: true},
		{ID: "yandex", Name: "Яндекс", Priority: 20, Weight: 100, Enabled: true},
		{ID: "dreame", Name: "Dreame", Priority: 21, Weight: 100, Enabled: true},
		{ID: "dyson", Name: "Dyson", Priority: 22, Weight: 100, Enabled: true},
	}
	res := plan.PickNextBrand(plan.PickNextBrandInput{
		Candidates:        cands,
		UsedBrandIDs:      []string{"yandex"},
		ReservedBrandIDs:  []string{"apple"}, // planned tomorrow
		MaxBrandsPerDay:   5,
		CurrentBrandCount: 1,
		Now:               now,
	})
	if res.StopDay || res.BrandID != "dreame" {
		t.Fatalf("want dreame, got %+v", res)
	}
}

func TestPickNextBrand_SkipsUsedAndReservedUntilEmpty(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	cands := []plan.Brand{
		{ID: "a", Name: "A", Priority: 1, Weight: 1, Enabled: true},
		{ID: "b", Name: "B", Priority: 2, Weight: 1, Enabled: true},
	}
	// only reserved left → still pick reserved
	res := plan.PickNextBrand(plan.PickNextBrandInput{
		Candidates:        cands,
		UsedBrandIDs:      []string{"a"},
		ReservedBrandIDs:  []string{"b"},
		CurrentBrandCount: 1,
		Now:               now,
	})
	if res.BrandID != "b" {
		t.Fatalf("want b when queue empty of free, got %+v", res)
	}
}

func TestPickNextBrand_MaxAndCutoff(t *testing.T) {
	cands := []plan.Brand{{ID: "x", Name: "X", Priority: 1, Enabled: true}}
	if r := plan.PickNextBrand(plan.PickNextBrandInput{
		Candidates: cands, MaxBrandsPerDay: 2, CurrentBrandCount: 2,
	}); !r.StopDay || r.Reason != "max_brands" {
		t.Fatalf("max: %+v", r)
	}
	if r := plan.PickNextBrand(plan.PickNextBrandInput{
		Candidates: cands, AfterCutoff: true,
	}); !r.StopDay || r.Reason != "after_cutoff" {
		t.Fatalf("cutoff: %+v", r)
	}
}

func TestPickNextBrand_Cooldown(t *testing.T) {
	now := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	last := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	cands := []plan.Brand{
		{ID: "cool", Name: "Cool", Priority: 1, CooldownDays: 5, LastCrawled: &last, Enabled: true},
		{ID: "ok", Name: "Ok", Priority: 2, Enabled: true},
	}
	res := plan.PickNextBrand(plan.PickNextBrandInput{Candidates: cands, Now: now})
	if res.BrandID != "ok" {
		t.Fatalf("cooldown should skip cool, got %+v", res)
	}
}
