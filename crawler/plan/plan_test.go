package plan_test

import (
	"testing"
	"time"

	"github.com/ibednov/go-lepsios/crawler/plan"
)

func brandsNY() []plan.Brand {
	// priority order matches category-pool-ny first week days 1–7
	names := []string{"Apple", "Samsung", "Xiaomi", "HONOR", "Huawei", "Sony", "POCO", "Realme", "Яндекс"}
	out := make([]plan.Brand, len(names))
	for i, n := range names {
		out[i] = plan.Brand{
			ID: n, Name: n, Priority: int16(i + 1), Weight: 300 - i*10, Enabled: true,
			Categories: []string{"smartphones"},
		}
	}
	return out
}

func TestGeneratePlan_EmptyHistoryFirstWeek(t *testing.T) {
	week := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC) // Mon 30.11
	days := plan.GeneratePlan(week, 42, brandsNY())
	if len(days) != 7 {
		t.Fatalf("want 7 days, got %d", len(days))
	}
	want := []string{"Apple", "Samsung", "Xiaomi", "HONOR", "Huawei", "Sony", "POCO"}
	for i, w := range want {
		if days[i].BrandName != w {
			t.Fatalf("day %d: want %s got %s", i+1, w, days[i].BrandName)
		}
		if days[i].Status != plan.DayPlanned {
			t.Fatalf("day %d status %s", i+1, days[i].Status)
		}
		if !days[i].Day.Equal(week.AddDate(0, 0, i)) {
			t.Fatalf("day %d date %v", i+1, days[i].Day)
		}
	}
	// same seed → same order
	days2 := plan.GeneratePlan(week, 42, brandsNY())
	for i := range days {
		if days[i].BrandID != days2[i].BrandID {
			t.Fatalf("not deterministic at %d", i)
		}
	}
}

func TestReconcile_DisabledDoesNotStart(t *testing.T) {
	day := plan.Day{ID: "d1", Day: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Status: plan.DayPlanned}
	now := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	res := plan.Reconcile(plan.ReconcileInput{
		Day: day, Settings: plan.Settings{CrawlEnabled: false, DayStartLocal: "03:00"}, Now: now,
	})
	if res.NewStatus != "" || res.Started {
		t.Fatalf("should not start: %+v", res)
	}
	if res.SkipReason != "crawl_disabled" {
		t.Fatalf("skip=%s", res.SkipReason)
	}
}

func TestReconcile_StartCreatesSkippedJobsAndPartial(t *testing.T) {
	day := plan.Day{ID: "d1", Day: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Status: plan.DayPlanned}
	now := time.Date(2026, 11, 30, 3, 0, 0, 0, time.UTC)
	res := plan.Reconcile(plan.ReconcileInput{
		Day: day,
		Settings: plan.Settings{
			CrawlEnabled: true, DayStartLocal: "03:00", Location: time.UTC,
		},
		Now:               now,
		AggregatorSources: []string{"onliner", "shopby"},
		ImplementedStages: map[string]bool{}, // none implemented
	})
	if !res.Started || res.NewStatus != plan.DayPartial {
		t.Fatalf("want started partial, got %+v", res)
	}
	if len(res.CreateJobs) < len(plan.StageOrder) {
		t.Fatalf("jobs=%d", len(res.CreateJobs))
	}
	for _, j := range res.CreateJobs {
		if j.Status != plan.JobSkipped || j.Error != plan.ErrStageNotImplemented {
			t.Fatalf("job %+v", j)
		}
	}
	// harvest × 2 sources
	harvest := 0
	for _, j := range res.CreateJobs {
		if j.Stage == plan.StageHarvest {
			harvest++
		}
	}
	if harvest != 2 {
		t.Fatalf("harvest jobs=%d", harvest)
	}
}

func TestReconcile_IdempotentJobKeys(t *testing.T) {
	existing := []plan.Job{
		{Stage: plan.StageHarvest, SourceID: "onliner", Status: plan.JobSkipped},
		{Stage: plan.StageNormalize, Status: plan.JobSkipped},
		{Stage: plan.StageUpsert, Status: plan.JobSkipped},
		{Stage: plan.StageShopDiscovery, Status: plan.JobSkipped},
		{Stage: plan.StageResolveURL, Status: plan.JobSkipped},
		{Stage: plan.StageFetch, Status: plan.JobSkipped},
	}
	day := plan.Day{ID: "d1", Day: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Status: plan.DayHarvesting}
	res := plan.Reconcile(plan.ReconcileInput{
		Day: day, Jobs: existing,
		Settings:          plan.Settings{CrawlEnabled: true},
		Now:               time.Date(2026, 11, 30, 4, 0, 0, 0, time.UTC),
		AggregatorSources: []string{"onliner"},
		ImplementedStages: map[string]bool{},
	})
	// missing harvest for shopby only if we pass both — pass only onliner so no creates
	if len(res.CreateJobs) != 0 {
		t.Fatalf("expected no creates, got %+v", res.CreateJobs)
	}
	if res.NewStatus != plan.DayPartial {
		t.Fatalf("status=%s", res.NewStatus)
	}
}

func TestReconcile_ForceStartIgnoresClock(t *testing.T) {
	day := plan.Day{ID: "d1", Day: time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC), Status: plan.DayPlanned}
	now := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC) // before day
	res := plan.Reconcile(plan.ReconcileInput{
		Day: day, ForceStart: true,
		Settings:          plan.Settings{CrawlEnabled: false, DayStartLocal: "03:00"},
		Now:               now,
		ImplementedStages: map[string]bool{},
	})
	if !res.Started {
		t.Fatalf("force start should work: %+v", res)
	}
}
