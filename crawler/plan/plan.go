// Package plan is product-neutral weekly crawl planning and day reconciliation.
// Hosts supply brands/settings/persistence; no catalog brand names live here.
package plan

import (
	"sort"
	"time"
)

// Plan / day / job statuses (wire values).
const (
	PlanDraft     = "draft"
	PlanApproved  = "approved"
	PlanActive    = "active"
	PlanCompleted = "completed"
	PlanCancelled = "cancelled"

	DayPlanned            = "planned"
	DayHarvesting         = "harvesting"
	DayNormalizing        = "normalizing"
	DayCreatingProducts   = "creating_products"
	DayDiscoveringShops   = "discovering_shops"
	DayResolvingURLs      = "resolving_urls"
	DayFetching           = "fetching"
	DayDone               = "done"
	DayPartial            = "partial"
	DayFailed             = "failed"
	DaySkipped            = "skipped"

	JobPlanned   = "planned"
	JobQueued    = "queued"
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobPartial   = "partial"
	JobFailed    = "failed"
	JobSkipped   = "skipped"
	JobCancelled = "cancelled"

	StageHarvest        = "harvest"
	StageNormalize      = "normalize"
	StageUpsert         = "upsert"
	StageShopDiscovery  = "shop_discovery"
	StageResolveURL     = "resolve_url"
	StageFetch          = "fetch"
	StageHourly         = "hourly"

	ErrStageNotImplemented = "stage_not_implemented"
)

// StageOrder is the day pipeline (hourly is separate).
var StageOrder = []string{
	StageHarvest, StageNormalize, StageUpsert,
	StageShopDiscovery, StageResolveURL, StageFetch,
}

// stageToDayStatus maps the active stage to the day status while that stage runs.
var stageToDayStatus = map[string]string{
	StageHarvest:       DayHarvesting,
	StageNormalize:     DayNormalizing,
	StageUpsert:        DayCreatingProducts,
	StageShopDiscovery: DayDiscoveringShops,
	StageResolveURL:    DayResolvingURLs,
	StageFetch:         DayFetching,
}

// Brand is one rotation candidate (host maps its own brand table).
type Brand struct {
	ID           string
	Name         string
	Priority     int16
	Weight       int
	CooldownDays int
	Categories   []string
	LastCrawled  *time.Time // date-only
	Enabled      bool
}

// Settings are operational knobs (defaults applied by host when missing).
type Settings struct {
	CrawlEnabled   bool
	DayStartLocal  string // "HH:MM", default "03:00"
	AutoApprove    bool
	Location       *time.Location // default UTC if nil
}

// DaySpec is one generated calendar day before persistence.
type DaySpec struct {
	Day        time.Time // date
	BrandID    string
	BrandName  string
	Categories []string
	Status     string
}

// JobSpec is a job the host should insert (idempotent on day+stage+source).
type JobSpec struct {
	Stage    string
	SourceID string // empty = no source
	Status   string
	Error    string
}

// Job is a persisted job snapshot for reconciliation.
type Job struct {
	ID       string
	Stage    string
	SourceID string
	Status   string
	Attempt  int
	Error    string
}

// Day is a persisted day snapshot for reconciliation.
type Day struct {
	ID            string
	Day           time.Time
	BrandID       string
	Status        string
	SkippedReason string
}

// GeneratePlan picks 7 brands for weekStart (Monday or any start date).
// Deterministic for a given seed + brand set. Empty crawl history (all
// LastCrawled nil) prefers lower Priority, then higher Weight, then Name.
// seed is reserved for weighted shuffle once history exists; with empty
// history the order is stable priority order (acceptance: Apple…POCO).
func GeneratePlan(weekStart time.Time, seed int64, brands []Brand) []DaySpec {
	_ = seed
	weekStart = dateOnly(weekStart)
	enabled := make([]Brand, 0, len(brands))
	for _, b := range brands {
		if b.Enabled && b.ID != "" {
			enabled = append(enabled, b)
		}
	}
	sort.SliceStable(enabled, func(i, j int) bool {
		if enabled[i].Priority != enabled[j].Priority {
			return enabled[i].Priority < enabled[j].Priority
		}
		if enabled[i].Weight != enabled[j].Weight {
			return enabled[i].Weight > enabled[j].Weight
		}
		return enabled[i].Name < enabled[j].Name
	})
	if len(enabled) > 7 {
		enabled = enabled[:7]
	}
	out := make([]DaySpec, 0, 7)
	for i := 0; i < 7; i++ {
		d := weekStart.AddDate(0, 0, i)
		spec := DaySpec{Day: d, Status: DayPlanned, Categories: nil}
		if i < len(enabled) {
			b := enabled[i]
			spec.BrandID = b.ID
			spec.BrandName = b.Name
			if len(b.Categories) > 0 {
				spec.Categories = append([]string(nil), b.Categories...)
			}
		}
		if spec.Categories == nil {
			spec.Categories = []string{}
		}
		out = append(out, spec)
	}
	return out
}

// ReconcileInput is one planner tick for a single day.
type ReconcileInput struct {
	Day               Day
	Jobs              []Job
	Settings          Settings
	Now               time.Time
	ForceStart        bool     // admin "start now"
	AggregatorSources []string // source ids for harvest jobs; may be empty
	// ImplementedStages: stages the host can run. Missing stages get skipped jobs.
	ImplementedStages map[string]bool
}

// ReconcileResult is the pure outcome; host applies it under a lock/tx.
type ReconcileResult struct {
	// NewStatus empty = no day status change.
	NewStatus     string
	Started       bool
	Finished      bool
	CreateJobs    []JobSpec
	// Skip when day already terminal or not yet due.
	SkipReason string
}

// Reconcile advances one day: start when due, create missing stage jobs
// (unimplemented → skipped), close day when all jobs terminal.
func Reconcile(in ReconcileInput) ReconcileResult {
	day := in.Day
	if isTerminalDay(day.Status) {
		return ReconcileResult{SkipReason: "terminal"}
	}
	if day.Status == DaySkipped {
		return ReconcileResult{SkipReason: "skipped"}
	}

	loc := in.Settings.Location
	if loc == nil {
		loc = time.UTC
	}
	now := in.Now.In(loc)

	// Start planned days.
	if day.Status == DayPlanned || day.Status == "" {
		if !in.ForceStart {
			if !in.Settings.CrawlEnabled {
				return ReconcileResult{SkipReason: "crawl_disabled"}
			}
			if !dayStartReached(day.Day, now, in.Settings.DayStartLocal) {
				return ReconcileResult{SkipReason: "not_due"}
			}
		}
		jobs := missingStageJobs(in.Jobs, in.AggregatorSources, in.ImplementedStages)
		// After creating skipped stubs, day is already partial if nothing is implemented.
		allUnimplemented := true
		for _, st := range StageOrder {
			if in.ImplementedStages[st] {
				allUnimplemented = false
				break
			}
		}
		status := DayHarvesting
		finished := false
		if allUnimplemented {
			status = DayPartial
			finished = true
		}
		return ReconcileResult{
			NewStatus:  status,
			Started:    true,
			Finished:   finished,
			CreateJobs: jobs,
		}
	}

	// Ensure jobs exist for current pipeline (idempotent inserts).
	missing := missingStageJobs(in.Jobs, in.AggregatorSources, in.ImplementedStages)
	if len(missing) > 0 {
		return ReconcileResult{CreateJobs: missing}
	}

	if !allJobsTerminal(in.Jobs) {
		return ReconcileResult{}
	}

	// Close day from job outcomes.
	anyOK, anyFail, anySkip := summarizeJobs(in.Jobs)
	switch {
	case anyFail && !anyOK:
		return ReconcileResult{NewStatus: DayFailed, Finished: true}
	case anyOK && !anyFail && !anySkip:
		return ReconcileResult{NewStatus: DayDone, Finished: true}
	default:
		// Mix of skipped/succeeded, or only skipped — expected while stages stubbed.
		return ReconcileResult{NewStatus: DayPartial, Finished: true}
	}
}

func missingStageJobs(existing []Job, aggregators []string, implemented map[string]bool) []JobSpec {
	have := map[string]struct{}{}
	for _, j := range existing {
		have[jobKey(j.Stage, j.SourceID)] = struct{}{}
	}
	var out []JobSpec
	for _, st := range StageOrder {
		ok := implemented[st]
		if st == StageHarvest {
			srcs := aggregators
			if len(srcs) == 0 {
				srcs = []string{""}
			}
			for _, src := range srcs {
				if _, exists := have[jobKey(st, src)]; exists {
					continue
				}
				spec := JobSpec{Stage: st, SourceID: src, Status: JobPlanned}
				if !ok {
					spec.Status = JobSkipped
					spec.Error = ErrStageNotImplemented
				}
				out = append(out, spec)
			}
			continue
		}
		if _, exists := have[jobKey(st, "")]; exists {
			continue
		}
		spec := JobSpec{Stage: st, Status: JobPlanned}
		if !ok {
			spec.Status = JobSkipped
			spec.Error = ErrStageNotImplemented
		}
		out = append(out, spec)
	}
	return out
}

func jobKey(stage, sourceID string) string { return stage + "\x00" + sourceID }

func allJobsTerminal(jobs []Job) bool {
	if len(jobs) == 0 {
		return false
	}
	for _, j := range jobs {
		if !isTerminalJob(j.Status) {
			return false
		}
	}
	return true
}

func summarizeJobs(jobs []Job) (anyOK, anyFail, anySkip bool) {
	for _, j := range jobs {
		switch j.Status {
		case JobSucceeded, JobPartial:
			anyOK = true
		case JobFailed:
			anyFail = true
		case JobSkipped, JobCancelled:
			anySkip = true
		}
	}
	return
}

func isTerminalJob(s string) bool {
	switch s {
	case JobSucceeded, JobPartial, JobFailed, JobSkipped, JobCancelled:
		return true
	default:
		return false
	}
}

func isTerminalDay(s string) bool {
	switch s {
	case DayDone, DayPartial, DayFailed, DaySkipped:
		return true
	default:
		return false
	}
}

func dayStartReached(day, now time.Time, startHHMM string) bool {
	day = dateOnly(day)
	nowDay := dateOnly(now)
	if nowDay.Before(day) {
		return false
	}
	if nowDay.After(day) {
		return true
	}
	h, m := parseHHMM(startHHMM)
	start := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, now.Location())
	return !now.Before(start)
}

func parseHHMM(s string) (h, m int) {
	h, m = 3, 0
	if len(s) < 4 {
		return
	}
	// "HH:MM"
	if s[1] == ':' {
		h = int(s[0] - '0')
		m = atoi2(s[2:])
		return
	}
	if s[2] == ':' {
		h = atoi2(s[0:2])
		m = atoi2(s[3:])
	}
	return
}

func atoi2(s string) int {
	n := 0
	for i := 0; i < len(s) && i < 2; i++ {
		c := s[i]
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// DayStatusForStage returns the day status string while stage is active.
func DayStatusForStage(stage string) string {
	if s, ok := stageToDayStatus[stage]; ok {
		return s
	}
	return DayHarvesting
}
