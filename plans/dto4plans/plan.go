// Package dto4plans holds the plan persistence DTO. Mirrors the
// dto4<module> packages used across the Sneat ecosystem's extension
// backends and this repo's own recordings/dto4recordings.
package dto4plans

import "time"

// PlanDbo is a space's manually-provisioned subscription-plan record,
// persisted at spaces/{spaceID}/ext/chatwright/plan/{const4plans.PlanDocID}.
// Billing is deferred (see this repo's README) — the ONLY way this record
// is written is plans.SetPlan.
type PlanDbo struct {
	// Plan is the plan id (plans.Plan) kept as a bare string so this DTO
	// package has no dependency on the plans package's Go type — mirrors
	// dto4recordings' independence from the recordings package.
	Plan string `json:"plan" firestore:"plan"`

	// ProvisionedAt is when this record was last written by SetPlan — a
	// space's first manual provisioning, or a later plan change. There is
	// no actor/audit trail in this slice (SetPlan takes no caller identity)
	// — see plans.SetPlan and README.md's "manual provisioning" section.
	ProvisionedAt time.Time `json:"provisionedAt" firestore:"provisionedAt"`
}
