package plans

import "testing"

var allPlans = []Plan{Free, Pro, Team, Company, Business, Enterprise}

func TestPlan_Valid(t *testing.T) {
	for _, p := range allPlans {
		if !p.Valid() {
			t.Errorf("%q should be valid", p)
		}
	}
	if Plan("bogus").Valid() {
		t.Error(`"bogus" should not be valid`)
	}
}

func TestPlanQuotas_EveryPlanDefinesEveryFeature(t *testing.T) {
	features := []Feature{
		FeatureRecordingsSaved,
		FeatureRecordingsComposed,
		FeatureTeamMembers,
		FeatureTeamMaxTeams,
		FeatureAIHostedTurnsMonthly,
	}
	for _, plan := range allPlans {
		for _, feature := range features {
			if _, ok := Quota(plan, feature); !ok {
				t.Errorf("PlanQuotas[%q] is missing %q", plan, feature)
			}
		}
	}
}

func TestQuota_Free(t *testing.T) {
	cases := map[Feature]int{
		FeatureRecordingsSaved:      10,
		FeatureRecordingsComposed:   5,
		FeatureTeamMembers:          5,
		FeatureTeamMaxTeams:         1,
		FeatureAIHostedTurnsMonthly: 100,
	}
	for feature, want := range cases {
		if got, ok := Quota(Free, feature); !ok || got != want {
			t.Errorf("Quota(Free, %q) = (%d, %v), want (%d, true)", feature, got, ok, want)
		}
	}
}

func TestQuota_Pro(t *testing.T) {
	cases := map[Feature]int{
		FeatureRecordingsSaved:      200,
		FeatureRecordingsComposed:   50,
		FeatureTeamMembers:          5,
		FeatureTeamMaxTeams:         1,
		FeatureAIHostedTurnsMonthly: 1000,
	}
	for feature, want := range cases {
		if got, ok := Quota(Pro, feature); !ok || got != want {
			t.Errorf("Quota(Pro, %q) = (%d, %v), want (%d, true)", feature, got, ok, want)
		}
	}
}

// TestQuota_Pro_SameStructureAsFree pins the founder rule that Pro is
// Free's structure (1 team, 5 members) with higher usage quotas — not a
// bigger team.
func TestQuota_Pro_SameStructureAsFree(t *testing.T) {
	for _, feature := range []Feature{FeatureTeamMembers, FeatureTeamMaxTeams} {
		proVal, _ := Quota(Pro, feature)
		freeVal, _ := Quota(Free, feature)
		if proVal != freeVal {
			t.Errorf("Quota(Pro, %q) = %d, want it to match Free's %d (same team structure)", feature, proVal, freeVal)
		}
	}
	for _, feature := range []Feature{FeatureRecordingsSaved, FeatureRecordingsComposed, FeatureAIHostedTurnsMonthly} {
		proVal, _ := Quota(Pro, feature)
		freeVal, _ := Quota(Free, feature)
		if proVal <= freeVal {
			t.Errorf("Quota(Pro, %q) = %d, want it higher than Free's %d (usage quota, not structure)", feature, proVal, freeVal)
		}
	}
}

func TestQuota_Team(t *testing.T) {
	cases := map[Feature]int{
		FeatureRecordingsSaved:      1000,
		FeatureRecordingsComposed:   200,
		FeatureTeamMembers:          10,
		FeatureTeamMaxTeams:         1,
		FeatureAIHostedTurnsMonthly: 2500,
	}
	for feature, want := range cases {
		if got, ok := Quota(Team, feature); !ok || got != want {
			t.Errorf("Quota(Team, %q) = (%d, %v), want (%d, true)", feature, got, ok, want)
		}
	}
}

func TestQuota_Company(t *testing.T) {
	cases := map[Feature]int{
		FeatureRecordingsSaved:      2000,
		FeatureRecordingsComposed:   500,
		FeatureTeamMembers:          10,
		FeatureTeamMaxTeams:         10,
		FeatureAIHostedTurnsMonthly: 5000,
	}
	for feature, want := range cases {
		if got, ok := Quota(Company, feature); !ok || got != want {
			t.Errorf("Quota(Company, %q) = (%d, %v), want (%d, true)", feature, got, ok, want)
		}
	}
}

func TestQuota_Business(t *testing.T) {
	cases := map[Feature]int{
		FeatureRecordingsSaved:      5000,
		FeatureRecordingsComposed:   1000,
		FeatureTeamMembers:          25,
		FeatureTeamMaxTeams:         20,
		FeatureAIHostedTurnsMonthly: 10000,
	}
	for feature, want := range cases {
		if got, ok := Quota(Business, feature); !ok || got != want {
			t.Errorf("Quota(Business, %q) = (%d, %v), want (%d, true)", feature, got, ok, want)
		}
	}
}

func TestQuota_Enterprise_AllUnlimited(t *testing.T) {
	for feature := range PlanQuotas[Free] {
		if got, ok := Quota(Enterprise, feature); !ok || got != Unlimited {
			t.Errorf("Quota(Enterprise, %q) = (%d, %v), want (%d, true)", feature, got, ok, Unlimited)
		}
	}
}

func TestQuota_UndefinedPlan(t *testing.T) {
	if _, ok := Quota(Plan("bogus"), FeatureRecordingsSaved); ok {
		t.Error("expected ok=false for an undefined plan")
	}
}
