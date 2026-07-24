// Package plans defines Chatwright Cloud's subscription plans, the Cloud
// features they gate, and the quota numbers attached to each plan — see
// PlanQuotas, this package's single source of truth.
//
// Billing is deferred (chatwright/backstage strategy/pricing.md, "Proposed
// plans v1"): a space's plan is manually provisioned, not purchased — see
// SetPlan and NewStoreResolver. This package accepts its storage dependency
// as a narrow interface (PlanStore) so it stays host-agnostic, mirroring
// the recordings package's wiring pattern — see this repo's README.
//
// Plan tiers (chatwright/backstage strategy/pricing.md; "SETTLED ladder v2",
// founder-settled 2026-07-24 — the final ladder, superseding the original
// "Pro" hypothesis, an interim Free/Team/Business-only amendment, and a
// second interim Free/Team/Company/Business/Enterprise amendment that
// dropped Pro):
//
//   - Free: 1 team, 5 members/team, bounded Cloud allowance.
//   - Pro: same 1-team/5-members structure as Free, higher usage quotas.
//   - Team: 1 team, up to 10 members.
//   - Company: up to 10 teams, 10 members/team.
//   - Business: up to 20 teams, 25 members/team.
//   - Enterprise: custom, unlimited everywhere in this package's config.
//
// Chatwright plans are bundled with the Sneat.work subscription (no
// separate Chatwright SKU) — see this repo's README, which also records
// which of these tiers are published today.
package plans

import "context"

// Plan is a Chatwright Cloud subscription plan id.
type Plan string

const (
	Free       Plan = "free"
	Pro        Plan = "pro"
	Team       Plan = "team"
	Company    Plan = "company"
	Business   Plan = "business"
	Enterprise Plan = "enterprise"
)

// Valid reports whether p is one of the plan ids this package defines.
func (p Plan) Valid() bool {
	switch p {
	case Free, Pro, Team, Company, Business, Enterprise:
		return true
	default:
		return false
	}
}

// Feature is a Cloud capability gated by plan quota. Only Cloud-operated
// value is gated — local/BYOK capability is unlimited on every plan; see
// this repo's README "Boundary rules".
type Feature string

const (
	// FeatureRecordingsSaved gates how many recordings a space may have
	// saved in Cloud storage at once. ENFORCED — see recordings.Service.
	FeatureRecordingsSaved Feature = "recordings.saved"

	// FeatureRecordingsComposed gates Composer-produced recordings, once a
	// saved recording's provenance is distinguished from a plain saved
	// recording. DEFINED, NOT ENFORCED YET: every recording saved through
	// this repo's current recordings slice counts against
	// FeatureRecordingsSaved regardless of provenance — see the TODO in
	// recordings.Service.SaveRecording and this repo's README.
	FeatureRecordingsComposed Feature = "recordings.composed"

	// FeatureTeamMembers gates members per team space. DEFINED, NOT
	// ENFORCED: no membership-management surface exists in this repo yet —
	// see README.md.
	FeatureTeamMembers Feature = "team.members"

	// FeatureTeamMaxTeams gates how many team spaces a plan may hold — Free
	// and Team are capped at a single team; Company and Business raise that
	// cap; only Enterprise is unlimited. DEFINED, NOT ENFORCED: team
	// creation/management lives Sneat-side, not in this repo — see
	// README.md.
	FeatureTeamMaxTeams Feature = "team.maxTeams"

	// FeatureAIHostedTurnsMonthly gates hosted (chatwright.dev-key)
	// AI-actor turns per month. BYOK AI-testing is unlimited on every plan
	// and is never gated by this feature. This is a per-tier allowance;
	// purchasable AI-credit top-ups beyond it are a future addition (the
	// credits model itself is not built yet — see README.md). DEFINED, NOT
	// ENFORCED: no hosted-AI endpoint exists in this repo yet — see
	// README.md.
	FeatureAIHostedTurnsMonthly Feature = "ai.hostedTurnsMonthly"
)

// Unlimited is the sentinel quota value meaning "no cap" for a
// (plan, feature) pair — Enterprise's numbers today. Corresponds to
// "Custom" / unlimited in the pricing doc.
const Unlimited = -1

// PlanQuotas is the single source of truth for every plan's numeric limits,
// per feature.
//
// founder-adjustable; single source of truth. Change a number here and
// every quota check in this repo picks it up. Numbers are the founder's
// settled plan-tier decision ("SETTLED ladder v2", 2026-07-24) recorded in
// chatwright/backstage strategy/pricing.md, "Proposed plans v1" —
// superseding the original "Pro" hypothesis and two interim amendments.
var PlanQuotas = map[Plan]map[Feature]int{
	Free: {
		FeatureRecordingsSaved:      10,
		FeatureRecordingsComposed:   5,
		FeatureTeamMembers:          5,
		FeatureTeamMaxTeams:         1,
		FeatureAIHostedTurnsMonthly: 100,
	},
	// Pro has Free's structure (1 team, 5 members/team) with higher usage
	// quotas — it is not a bigger team, just more Cloud usage headroom.
	Pro: {
		FeatureRecordingsSaved:      200,
		FeatureRecordingsComposed:   50,
		FeatureTeamMembers:          5,
		FeatureTeamMaxTeams:         1,
		FeatureAIHostedTurnsMonthly: 1000,
	},
	Team: {
		FeatureRecordingsSaved:      1000,
		FeatureRecordingsComposed:   200,
		FeatureTeamMembers:          10,
		FeatureTeamMaxTeams:         1,
		FeatureAIHostedTurnsMonthly: 2500,
	},
	Company: {
		FeatureRecordingsSaved:      2000,
		FeatureRecordingsComposed:   500,
		FeatureTeamMembers:          10,
		FeatureTeamMaxTeams:         10,
		FeatureAIHostedTurnsMonthly: 5000,
	},
	Business: {
		FeatureRecordingsSaved:      5000,
		FeatureRecordingsComposed:   1000,
		FeatureTeamMembers:          25,
		FeatureTeamMaxTeams:         20,
		FeatureAIHostedTurnsMonthly: 10000,
	},
	Enterprise: {
		FeatureRecordingsSaved:      Unlimited,
		FeatureRecordingsComposed:   Unlimited,
		FeatureTeamMembers:          Unlimited,
		FeatureTeamMaxTeams:         Unlimited,
		FeatureAIHostedTurnsMonthly: Unlimited,
	},
}

// Quota returns feature's numeric limit for plan (Unlimited for no cap),
// and whether the (plan, feature) pair is defined in PlanQuotas at all.
func Quota(plan Plan, feature Feature) (limit int, ok bool) {
	features, ok := PlanQuotas[plan]
	if !ok {
		return 0, false
	}
	limit, ok = features[feature]
	return limit, ok
}

// PlanResolver resolves a space's current subscription plan. Every
// implementation must default to Free when no plan record exists — see
// NewStoreResolver, the store-backed implementation the Sneat-Go host
// wires in production.
type PlanResolver interface {
	Plan(ctx context.Context, spaceID string) (Plan, error)
}
