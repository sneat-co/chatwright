package plans

import (
	"context"
	"errors"
	"fmt"
)

// storePlanResolver implements PlanResolver over a PlanStore, defaulting to
// Free when no plan record exists.
type storePlanResolver struct {
	store PlanStore
}

// NewStoreResolver wires a PlanResolver over a PlanStore. This is the
// implementation the Sneat-Go host wires in production, over its
// Firestore-backed dalgo database (NewDalgoStore).
func NewStoreResolver(store PlanStore) PlanResolver {
	return &storePlanResolver{store: store}
}

func (r *storePlanResolver) Plan(ctx context.Context, spaceID string) (Plan, error) {
	plan, err := r.store.Get(ctx, spaceID)
	if err != nil {
		if errors.Is(err, ErrPlanNotSet) {
			return Free, nil
		}
		return "", fmt.Errorf("plans: resolve plan: %w", err)
	}
	return plan, nil
}

// SetPlan manually provisions spaceID onto plan — the ONLY way a space's
// plan changes in this slice; billing (Stripe) is deferred (see this
// repo's README "manual provisioning" section). A founder/operator calls
// this directly (e.g. a one-off script or a future internal admin tool)
// against a PlanStore wired over the production database.
func SetPlan(ctx context.Context, store PlanStore, spaceID string, plan Plan) error {
	if !plan.Valid() {
		return fmt.Errorf("plans: invalid plan %q", plan)
	}
	return store.Set(ctx, spaceID, plan)
}
