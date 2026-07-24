package plans

import (
	"context"
	"errors"
)

// ErrPlanNotSet is returned by PlanStore.Get when spaceID has no plan
// record — i.e. it has never been manually provisioned. NewStoreResolver's
// PlanResolver treats this as Free, not an error.
var ErrPlanNotSet = errors.New("plans: plan not set")

// PlanStore persists a space's manually-provisioned plan record. Mirrors
// recordings.RecordingStore's seam: production wires NewDalgoStore over a
// real dalgo.DB (dalgo2firestore in Sneat-Go); tests wire it over
// dalgo2memory.
type PlanStore interface {
	// Get returns spaceID's plan, or ErrPlanNotSet if no record exists.
	Get(ctx context.Context, spaceID string) (Plan, error)
	// Set writes (or overwrites) spaceID's plan record.
	Set(ctx context.Context, spaceID string, plan Plan) error
}
