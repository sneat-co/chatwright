package plans

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
)

// newMemoryDB returns a strict in-memory dalgo database emulating Firestore's
// transaction ordering. We use dalgo2memory.New with an explicit
// FirestoreProfile rather than sneatcoretesting.NewInMemoryTestDB because
// chatwright does not, and should not, depend on
// github.com/sneat-co/sneat-go-core.
func newMemoryDB() dal.DB {
	return dalgo2memory.New(dalgo2memory.FirestoreProfile())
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

type mockPlanStore struct {
	get func(ctx context.Context, spaceID string) (Plan, error)
	set func(ctx context.Context, spaceID string, plan Plan) error
}

func (m mockPlanStore) Get(ctx context.Context, spaceID string) (Plan, error) {
	if m.get != nil {
		return m.get(ctx, spaceID)
	}
	return Free, nil
}

func (m mockPlanStore) Set(ctx context.Context, spaceID string, plan Plan) error {
	if m.set != nil {
		return m.set(ctx, spaceID, plan)
	}
	return nil
}

func TestStoreResolver_StoreError(t *testing.T) {
	dbErr := errors.New("underlying db error")
	store := mockPlanStore{
		get: func(ctx context.Context, spaceID string) (Plan, error) {
			return "", dbErr
		},
	}
	resolver := NewStoreResolver(store)
	_, err := resolver.Plan(context.Background(), "space1")
	if !errors.Is(err, dbErr) {
		t.Fatalf("expected dbErr, got %v", err)
	}
}

type customReadTransaction struct {
	dal.ReadTransaction
	mockGet func(ctx context.Context, record record.Record) error
}

func (t customReadTransaction) Get(ctx context.Context, record record.Record) error {
	if t.mockGet != nil {
		return t.mockGet(ctx, record)
	}
	return t.ReadTransaction.Get(ctx, record)
}

type customReadwriteTransaction struct {
	dal.ReadwriteTransaction
	mockSet func(ctx context.Context, record record.Record) error
}

func (t customReadwriteTransaction) Set(ctx context.Context, record record.Record) error {
	if t.mockSet != nil {
		return t.mockSet(ctx, record)
	}
	return t.ReadwriteTransaction.Set(ctx, record)
}

type customDB struct {
	dal.DB
	mockReadonlyTx  func(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error
	mockReadwriteTx func(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error
}

func (db customDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	if db.mockReadonlyTx != nil {
		return db.mockReadonlyTx(ctx, f, options...)
	}
	return db.DB.RunReadonlyTransaction(ctx, f, options...)
}

func (db customDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	if db.mockReadwriteTx != nil {
		return db.mockReadwriteTx(ctx, f, options...)
	}
	return db.DB.RunReadwriteTransaction(ctx, f, options...)
}

func TestDalgoStore_Get_UnexpectedError(t *testing.T) {
	readErr := errors.New("read failed")
	cdb := customDB{
		DB: newMemoryDB(),
		mockReadonlyTx: func(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
			return f(ctx, customReadTransaction{
				mockGet: func(ctx context.Context, record record.Record) error {
					return readErr
				},
			})
		},
	}
	store := NewDalgoStore(cdb)
	_, err := store.Get(context.Background(), "space1")
	if !errors.Is(err, readErr) {
		t.Fatalf("expected readErr, got %v", err)
	}
}

func TestDalgoStore_Set_Error(t *testing.T) {
	writeErr := errors.New("write failed")
	cdb := customDB{
		DB: newMemoryDB(),
		mockReadwriteTx: func(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
			return f(ctx, customReadwriteTransaction{
				mockSet: func(ctx context.Context, record record.Record) error {
					return writeErr
				},
			})
		},
	}
	store := NewDalgoStore(cdb)
	err := store.Set(context.Background(), "space1", Pro)
	if !errors.Is(err, writeErr) {
		t.Fatalf("expected writeErr, got %v", err)
	}
}
