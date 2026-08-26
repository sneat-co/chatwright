package plans

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
)

// newMemoryDB returns a strict in-memory dalgo database emulating Firestore's
// transaction ordering. We use dalgo2memory.New with an explicit
// FirestoreProfile rather than sneatcoretesting.NewInMemoryTestDB because
// chatwright does not, and should not, depend on
// github.com/sneat-co/sneat-go-core.
func newMemoryDB() dal.DB {
	return dalgo2memory.New(dalgo2memory.FirestoreProfile(), dalgo2memory.WithNoReadsAfterWritesInTransaction())
}

func TestStoreResolver_DefaultsToFree(t *testing.T) {
	store := NewDalgoStore(newMemoryDB())
	resolver := NewStoreResolver(store)

	plan, err := resolver.Plan(context.Background(), "space1")
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if plan != Free {
		t.Fatalf("plan = %q, want %q (default when no plan record exists)", plan, Free)
	}
}

func TestStoreResolver_OverrideAfterSetPlan(t *testing.T) {
	ctx := context.Background()
	store := NewDalgoStore(newMemoryDB())
	resolver := NewStoreResolver(store)

	if err := SetPlan(ctx, store, "space1", Business); err != nil {
		t.Fatalf("SetPlan: %v", err)
	}

	plan, err := resolver.Plan(ctx, "space1")
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if plan != Business {
		t.Fatalf("plan = %q, want %q", plan, Business)
	}
}

func TestStoreResolver_OverrideToPro(t *testing.T) {
	ctx := context.Background()
	store := NewDalgoStore(newMemoryDB())
	resolver := NewStoreResolver(store)

	if err := SetPlan(ctx, store, "space1", Pro); err != nil {
		t.Fatalf("SetPlan: %v", err)
	}

	plan, err := resolver.Plan(ctx, "space1")
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if plan != Pro {
		t.Fatalf("plan = %q, want %q", plan, Pro)
	}
}

func TestStoreResolver_OverrideIsPerSpace(t *testing.T) {
	ctx := context.Background()
	store := NewDalgoStore(newMemoryDB())
	resolver := NewStoreResolver(store)

	if err := SetPlan(ctx, store, "space1", Team); err != nil {
		t.Fatalf("SetPlan: %v", err)
	}

	plan1, err := resolver.Plan(ctx, "space1")
	if err != nil {
		t.Fatalf("Plan(space1): %v", err)
	}
	if plan1 != Team {
		t.Fatalf("space1 plan = %q, want %q", plan1, Team)
	}

	plan2, err := resolver.Plan(ctx, "space2")
	if err != nil {
		t.Fatalf("Plan(space2): %v", err)
	}
	if plan2 != Free {
		t.Fatalf("space2 (never provisioned) plan = %q, want %q", plan2, Free)
	}
}

func TestStoreResolver_SetPlanTwice_LastWriteWins(t *testing.T) {
	ctx := context.Background()
	store := NewDalgoStore(newMemoryDB())
	resolver := NewStoreResolver(store)

	if err := SetPlan(ctx, store, "space1", Team); err != nil {
		t.Fatalf("SetPlan(Team): %v", err)
	}
	if err := SetPlan(ctx, store, "space1", Business); err != nil {
		t.Fatalf("SetPlan(Business): %v", err)
	}

	plan, err := resolver.Plan(ctx, "space1")
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if plan != Business {
		t.Fatalf("plan = %q, want %q (last SetPlan should win)", plan, Business)
	}
}

func TestSetPlan_RejectsInvalidPlan(t *testing.T) {
	store := NewDalgoStore(newMemoryDB())
	err := SetPlan(context.Background(), store, "space1", Plan("bogus"))
	if err == nil {
		t.Fatal("expected an error for an invalid plan id")
	}
}

func TestPlanStore_Get_ErrPlanNotSet(t *testing.T) {
	store := NewDalgoStore(newMemoryDB())
	_, err := store.Get(context.Background(), "space1")
	if !errors.Is(err, ErrPlanNotSet) {
		t.Fatalf("expected ErrPlanNotSet, got %v", err)
	}
}
