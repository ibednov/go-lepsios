package plan

import (
	"sort"
	"time"
)

// Day-brand wire values (crawl_plan_day_brand).
const (
	DayBrandSourcePlanned  = "planned"
	DayBrandSourceAutoNext = "auto_next"

	DayBrandRunning   = "running"
	DayBrandExhausted = "exhausted"
	DayBrandStopped   = "stopped"
	DayBrandFailed    = "failed"
)

// BrandCounters are stage funnel counters used by IsBrandExhausted.
// Host aggregates them from crawl_job.counters for the day brand's last pass.
type BrandCounters struct {
	NewCandidates    int
	PendingClusters  int
	PendingDiscovery int
	PendingResolve   int
}

// DayBrand is one brand slot inside a calendar day (planned or auto_next).
type DayBrand struct {
	ID        string
	DayID     string
	BrandID   string
	Seq       int16
	Source    string
	Status    string
	StartedAt *time.Time
	Finished  *time.Time
	Counters  BrandCounters
}

// IsBrandExhausted is true when harvest produced no new candidates and all
// cluster/discovery/resolve queues for the brand are empty.
func IsBrandExhausted(c BrandCounters) bool {
	return c.NewCandidates == 0 &&
		c.PendingClusters == 0 &&
		c.PendingDiscovery == 0 &&
		c.PendingResolve == 0
}

// PickNextBrandInput is the pure input for choosing the next day brand.
type PickNextBrandInput struct {
	// Candidates are enabled brands (any order); selection re-sorts them.
	Candidates []Brand
	// UsedBrandIDs already appear on this day (planned + auto_next).
	UsedBrandIDs []string
	// ReservedBrandIDs are planned on nearby future days — skip while queue has others.
	ReservedBrandIDs []string
	// MaxBrandsPerDay from settings (0 = unlimited).
	MaxBrandsPerDay int
	// CurrentBrandCount is how many day_brand rows the day already has.
	CurrentBrandCount int
	// AfterCutoff is true when local clock is past no_new_brand_after_local.
	AfterCutoff bool
	// Now is used only for cooldown vs LastCrawled (date-only).
	Now time.Time
}

// PickNextBrandResult is the pure outcome; empty BrandID means stop the day.
type PickNextBrandResult struct {
	BrandID  string
	StopDay  bool
	Reason   string // exhausted_queue | max_brands | after_cutoff | no_candidates
	Brand    *Brand // set when BrandID != ""
}

// PickNextBrand chooses the next brand for auto_next on a day.
// Order: lower Priority, then higher Weight, then Name. Skips used IDs,
// cooldown-blocked brands, and (while alternatives exist) reserved nearby-day brands.
func PickNextBrand(in PickNextBrandInput) PickNextBrandResult {
	if in.AfterCutoff {
		return PickNextBrandResult{StopDay: true, Reason: "after_cutoff"}
	}
	if in.MaxBrandsPerDay > 0 && in.CurrentBrandCount >= in.MaxBrandsPerDay {
		return PickNextBrandResult{StopDay: true, Reason: "max_brands"}
	}

	used := toSet(in.UsedBrandIDs)
	reserved := toSet(in.ReservedBrandIDs)
	nowDay := dateOnly(in.Now)

	var pool []Brand
	for _, b := range in.Candidates {
		if !b.Enabled || b.ID == "" {
			continue
		}
		if _, ok := used[b.ID]; ok {
			continue
		}
		if b.CooldownDays > 0 && b.LastCrawled != nil {
			// available again on LastCrawled + cooldown_days
			avail := dateOnly(*b.LastCrawled).AddDate(0, 0, b.CooldownDays)
			if nowDay.Before(avail) {
				continue
			}
		}
		pool = append(pool, b)
	}
	if len(pool) == 0 {
		return PickNextBrandResult{StopDay: true, Reason: "no_candidates"}
	}

	sort.SliceStable(pool, func(i, j int) bool {
		if pool[i].Priority != pool[j].Priority {
			return pool[i].Priority < pool[j].Priority
		}
		if pool[i].Weight != pool[j].Weight {
			return pool[i].Weight > pool[j].Weight
		}
		return pool[i].Name < pool[j].Name
	})

	// Prefer non-reserved; if only reserved left, take them (queue empty of free brands).
	var free []Brand
	for _, b := range pool {
		if _, ok := reserved[b.ID]; !ok {
			free = append(free, b)
		}
	}
	pickFrom := free
	if len(pickFrom) == 0 {
		pickFrom = pool
	}
	b := pickFrom[0]
	cp := b
	return PickNextBrandResult{BrandID: b.ID, Brand: &cp}
}

func toSet(ids []string) map[string]struct{} {
	m := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		m[id] = struct{}{}
	}
	return m
}
