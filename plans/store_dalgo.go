package plans

import (
	"context"
	"fmt"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"

	"github.com/sneat-co/chatwright/plans/const4plans"
	"github.com/sneat-co/chatwright/plans/dto4plans"
)

const spacesCollection = "spaces"
const extCollection = "ext"

// nowFunc is a seam so tests can pin ProvisionedAt.
var nowFunc = time.Now

// moduleKey builds the dalgo key for spaces/{spaceID}/ext/chatwright —
// mirrors recordings/store_dalgo.go's moduleKey (duplicated, not shared,
// so plans/ has zero dependency on recordings/).
func moduleKey(spaceID string) *record.Key {
	space := record.NewKeyWithID(spacesCollection, spaceID)
	return record.NewKeyWithParentAndID(space, extCollection, const4plans.ModuleID)
}

// planKey builds the dalgo key for
// spaces/{spaceID}/ext/chatwright/plan/{const4plans.PlanDocID}.
func planKey(spaceID string) *record.Key {
	return record.NewKeyWithParentAndID(moduleKey(spaceID), const4plans.PlanCollection, const4plans.PlanDocID)
}

type dalgoStore struct{ db dal.DB }

// NewDalgoStore returns a PlanStore backed by the given dalgo database
// (dalgo2memory for tests; a Firestore-backed dalgo DB in production, wired
// by the Sneat-Go host).
func NewDalgoStore(db dal.DB) PlanStore { return &dalgoStore{db: db} }

func (s *dalgoStore) Get(ctx context.Context, spaceID string) (Plan, error) {
	var dbo dto4plans.PlanDbo
	err := s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		rec := record.NewRecordWithData(planKey(spaceID), &dbo)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return ErrPlanNotSet
			}
			return fmt.Errorf("failed to read plan: %w", err)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return Plan(dbo.Plan), nil
}

func (s *dalgoStore) Set(ctx context.Context, spaceID string, plan Plan) error {
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		dbo := dto4plans.PlanDbo{Plan: string(plan), ProvisionedAt: nowFunc()}
		rec := record.NewRecordWithData(planKey(spaceID), &dbo)
		rec.SetError(nil) // mark data valid for write (dalgo2firestore reads record.Data())
		if err := tx.Set(ctx, rec); err != nil {
			return fmt.Errorf("failed to set plan: %w", err)
		}
		return nil
	})
}
