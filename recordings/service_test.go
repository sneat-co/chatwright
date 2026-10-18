package recordings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"

	"github.com/sneat-co/chatwright/plans"
	"github.com/sneat-co/chatwright/quota"
)

type stubAccess struct {
	member bool
	err    error
}

func (s stubAccess) IsMember(context.Context, string, string) (bool, error) {
	return s.member, s.err
}

type stubPersonalSpace struct {
	spaceID string
	err     error
}

func (s stubPersonalSpace) PersonalSpaceID(context.Context, string) (string, error) {
	return s.spaceID, s.err
}

// stubPlanResolver is a fixed-plan plans.PlanResolver, so recordings' tests
// stay independent of the plans package's own store-backed resolver tests.
type stubPlanResolver struct {
	plan plans.Plan
}

func (s stubPlanResolver) Plan(context.Context, string) (plans.Plan, error) {
	return s.plan, nil
}

// newMemoryDB returns a strict in-memory dalgo database: a transaction cannot
// read after its first write, mirroring Firestore. Mirrors
// sneat-go-core/sneatcoretesting.NewMemoryDB without depending on it — this
// module stays independent of the Sneat-Go host (see package doc).
//
// We use dalgo2memory.New with an explicit FirestoreProfile rather than
// sneatcoretesting.NewInMemoryTestDB because chatwright does not, and should
// not, depend on github.com/sneat-co/sneat-go-core (see package doc above).
func newMemoryDB() dal.DB {
	return dalgo2memory.New(dalgo2memory.FirestoreProfile())
}

// newSvc wires a Service on the Free plan (this package's tests never save
// enough recordings to approach Free's plans.FeatureRecordingsSaved limit,
// so existing save/list/get behavior is unaffected by quota enforcement).
// See newSvcWithPlan for tests that need a different plan.
func newSvc(member bool) (*Service, RecordingStore) {
	return newSvcWithPlan(member, plans.Free)
}

func newSvcWithPlan(member bool, plan plans.Plan) (*Service, RecordingStore) {
	store := NewDalgoStore(newMemoryDB())
	quotaGate := quota.NewService(stubPlanResolver{plan: plan})
	return NewService(store, stubAccess{member: member}, stubPersonalSpace{spaceID: "personal-u1"}, quotaGate), store
}

const validBundle = `{"format":"https://chatwright.dev/formats/run-bundle/v1","metadata":{"createdAt":"2026-07-23T00:00:00Z"},"runs":[{"id":"r1","platform":"telegram"}]}`

func TestService_SaveRecording_OK(t *testing.T) {
	ctx := context.Background()
	svc, store := newSvc(true)

	rec, err := svc.SaveRecording(ctx, "u1", []byte(validBundle))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if rec.ID == "" {
		t.Fatal("expected a generated id")
	}
	if rec.SpaceID != "personal-u1" {
		t.Fatalf("expected save into the caller's personal space, got %q", rec.SpaceID)
	}
	if rec.Dbo.CreatedBy != "u1" {
		t.Fatalf("expected createdBy u1, got %q", rec.Dbo.CreatedBy)
	}
	if rec.Dbo.Format != "https://chatwright.dev/formats/run-bundle/v1" {
		t.Fatalf("format not preserved: %q", rec.Dbo.Format)
	}
	if rec.Dbo.Platform != "telegram" {
		t.Fatalf("expected platform extracted from first run, got %q", rec.Dbo.Platform)
	}
	if rec.Dbo.Title != "Untitled recording" {
		t.Fatalf("expected default title, got %q", rec.Dbo.Title)
	}
	if rec.Dbo.SizeBytes != len(validBundle) {
		t.Fatalf("sizeBytes = %d, want %d", rec.Dbo.SizeBytes, len(validBundle))
	}

	got, err := store.Get(ctx, "personal-u1", rec.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got.Dbo.Bundle) != validBundle {
		t.Fatalf("persisted bundle mismatch:\n got: %s\nwant: %s", got.Dbo.Bundle, validBundle)
	}
}

func TestService_SaveRecording_TitleFromMetadata(t *testing.T) {
	svc, _ := newSvc(true)
	bundle := `{"format":"https://chatwright.dev/formats/run-bundle/v1","metadata":{"createdAt":"2026-07-23T00:00:00Z","title":"Greetbot happy path"},"runs":[]}`
	rec, err := svc.SaveRecording(context.Background(), "u1", []byte(bundle))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if rec.Dbo.Title != "Greetbot happy path" {
		t.Fatalf("title = %q, want %q", rec.Dbo.Title, "Greetbot happy path")
	}
}

func TestService_SaveRecording_NoRuns_EmptyPlatform(t *testing.T) {
	svc, _ := newSvc(true)
	bundle := `{"format":"https://chatwright.dev/formats/run-bundle/v1","metadata":{"createdAt":"2026-07-23T00:00:00Z"},"runs":[]}`
	rec, err := svc.SaveRecording(context.Background(), "u1", []byte(bundle))
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if rec.Dbo.Platform != "" {
		t.Fatalf("expected empty platform for a bundle with no runs, got %q", rec.Dbo.Platform)
	}
}

func TestService_SaveRecording_InvalidJSON(t *testing.T) {
	svc, _ := newSvc(true)
	_, err := svc.SaveRecording(context.Background(), "u1", []byte(`not json`))
	if !errors.Is(err, ErrInvalidBundle) {
		t.Fatalf("expected ErrInvalidBundle, got %v", err)
	}
}

func TestService_SaveRecording_WrongFormat(t *testing.T) {
	svc, _ := newSvc(true)
	bundle := `{"format":"https://example.com/not-a-run-bundle","metadata":{"createdAt":"2026-07-23T00:00:00Z"},"runs":[]}`
	_, err := svc.SaveRecording(context.Background(), "u1", []byte(bundle))
	if !errors.Is(err, ErrInvalidBundle) {
		t.Fatalf("expected ErrInvalidBundle, got %v", err)
	}
}

func TestService_SaveRecording_MissingFormat(t *testing.T) {
	svc, _ := newSvc(true)
	bundle := `{"metadata":{"createdAt":"2026-07-23T00:00:00Z"},"runs":[]}`
	_, err := svc.SaveRecording(context.Background(), "u1", []byte(bundle))
	if !errors.Is(err, ErrInvalidBundle) {
		t.Fatalf("expected ErrInvalidBundle, got %v", err)
	}
}

func TestService_SaveRecording_TooLargeForUpload(t *testing.T) {
	svc, _ := newSvc(true)
	oversized := make([]byte, MaxUploadBytes+1)
	_, err := svc.SaveRecording(context.Background(), "u1", oversized)
	if !errors.Is(err, ErrRecordingTooLarge) {
		t.Fatalf("expected ErrRecordingTooLarge, got %v", err)
	}
}

func TestService_SaveRecording_ExceedsStorageCap(t *testing.T) {
	svc, _ := newSvc(true)
	// A valid bundle whose size sits strictly between MaxStoredBundleBytes and
	// MaxUploadBytes: padded via a big string metadata-adjacent field so it
	// still parses as valid JSON with the right format prefix.
	padding := strings.Repeat("x", MaxStoredBundleBytes+1024)
	bundle := `{"format":"https://chatwright.dev/formats/run-bundle/v1","metadata":{"createdAt":"2026-07-23T00:00:00Z"},"runs":[],"_padding":"` + padding + `"}`
	if len(bundle) <= MaxStoredBundleBytes || len(bundle) > MaxUploadBytes {
		t.Fatalf("test bundle size %d not between the two caps (%d, %d)", len(bundle), MaxStoredBundleBytes, MaxUploadBytes)
	}
	_, err := svc.SaveRecording(context.Background(), "u1", []byte(bundle))
	if !errors.Is(err, ErrRecordingExceedsStorage) {
		t.Fatalf("expected ErrRecordingExceedsStorage, got %v", err)
	}
}

func TestService_SaveRecording_PersonalSpaceResolveError(t *testing.T) {
	store := NewDalgoStore(newMemoryDB())
	quotaGate := quota.NewService(stubPlanResolver{plan: plans.Free})
	svc := NewService(store, stubAccess{member: true}, stubPersonalSpace{err: errors.New("boom")}, quotaGate)
	_, err := svc.SaveRecording(context.Background(), "u1", []byte(validBundle))
	if err == nil {
		t.Fatal("expected an error when personal-space resolution fails")
	}
}

func TestService_ListRecordings(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(true)
	if _, err := svc.SaveRecording(ctx, "u1", []byte(validBundle)); err != nil {
		t.Fatalf("seed 1: %v", err)
	}
	if _, err := svc.SaveRecording(ctx, "u1", []byte(validBundle)); err != nil {
		t.Fatalf("seed 2: %v", err)
	}

	summaries, err := svc.ListRecordings(ctx, "personal-u1", "u1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(summaries) != 2 {
		t.Fatalf("expected 2 recordings, got %d", len(summaries))
	}
	for _, s := range summaries {
		if s.ID == "" {
			t.Fatal("summary missing id")
		}
	}
}

func TestService_ListRecordings_NonMember(t *testing.T) {
	svc, _ := newSvc(false)
	_, err := svc.ListRecordings(context.Background(), "personal-u1", "u2")
	if !errors.Is(err, ErrNotSpaceMember) {
		t.Fatalf("expected ErrNotSpaceMember, got %v", err)
	}
}

func TestService_GetRecording(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(true)
	saved, err := svc.SaveRecording(ctx, "u1", []byte(validBundle))
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	got, err := svc.GetRecording(ctx, "personal-u1", saved.ID, "u1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if string(got.Dbo.Bundle) != validBundle {
		t.Fatalf("expected the full bundle back, got %s", got.Dbo.Bundle)
	}
}

func TestService_GetRecording_NotFound(t *testing.T) {
	svc, _ := newSvc(true)
	_, err := svc.GetRecording(context.Background(), "personal-u1", "missing", "u1")
	if !errors.Is(err, ErrRecordingNotFound) {
		t.Fatalf("expected ErrRecordingNotFound, got %v", err)
	}
}

func TestService_GetRecording_NonMember(t *testing.T) {
	svc, _ := newSvc(false)
	_, err := svc.GetRecording(context.Background(), "personal-u1", "any", "u2")
	if !errors.Is(err, ErrNotSpaceMember) {
		t.Fatalf("expected ErrNotSpaceMember, got %v", err)
	}
}

func TestService_SaveRecording_QuotaMetadata(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(true)

	if _, err := svc.SaveRecording(ctx, "u1", []byte(validBundle)); err != nil {
		t.Fatalf("save 1: %v", err)
	}
	if _, err := svc.SaveRecording(ctx, "u1", []byte(validBundle)); err != nil {
		t.Fatalf("save 2: %v", err)
	}

	meta, err := svc.RecordingsQuota(ctx, "personal-u1")
	if err != nil {
		t.Fatalf("quota: %v", err)
	}
	if meta.Feature != plans.FeatureRecordingsSaved {
		t.Fatalf("feature = %q, want %q", meta.Feature, plans.FeatureRecordingsSaved)
	}
	if meta.Used != 2 {
		t.Fatalf("used = %d, want 2", meta.Used)
	}
	freeLimit, _ := plans.Quota(plans.Free, plans.FeatureRecordingsSaved)
	if meta.Limit != freeLimit {
		t.Fatalf("limit = %d, want %d", meta.Limit, freeLimit)
	}
	if meta.Plan != plans.Free {
		t.Fatalf("plan = %q, want %q", meta.Plan, plans.Free)
	}
}

func TestService_SaveRecording_AtLimit_LimitError(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvc(true)

	freeLimit, _ := plans.Quota(plans.Free, plans.FeatureRecordingsSaved)
	for i := 0; i < freeLimit; i++ {
		if _, err := svc.SaveRecording(ctx, "u1", []byte(validBundle)); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}

	_, err := svc.SaveRecording(ctx, "u1", []byte(validBundle))
	var limitErr *quota.LimitError
	if !errors.As(err, &limitErr) {
		t.Fatalf("expected a *quota.LimitError at the limit, got %v", err)
	}
	if limitErr.Feature != plans.FeatureRecordingsSaved {
		t.Fatalf("feature = %q, want %q", limitErr.Feature, plans.FeatureRecordingsSaved)
	}
	if limitErr.Used != freeLimit {
		t.Fatalf("used = %d, want %d", limitErr.Used, freeLimit)
	}
	if limitErr.Limit != freeLimit {
		t.Fatalf("limit = %d, want %d", limitErr.Limit, freeLimit)
	}
	if limitErr.Plan != plans.Free {
		t.Fatalf("plan = %q, want %q", limitErr.Plan, plans.Free)
	}
}

func TestService_SaveRecording_EnterpriseUnlimited(t *testing.T) {
	ctx := context.Background()
	svc, _ := newSvcWithPlan(true, plans.Enterprise)

	// Well past the Free limit; Enterprise must never be gated.
	freeLimit, _ := plans.Quota(plans.Free, plans.FeatureRecordingsSaved)
	for i := 0; i < freeLimit+2; i++ {
		if _, err := svc.SaveRecording(ctx, "u1", []byte(validBundle)); err != nil {
			t.Fatalf("save %d: %v", i, err)
		}
	}

	meta, err := svc.RecordingsQuota(ctx, "personal-u1")
	if err != nil {
		t.Fatalf("quota: %v", err)
	}
	if meta.Limit != plans.Unlimited {
		t.Fatalf("limit = %d, want plans.Unlimited (%d)", meta.Limit, plans.Unlimited)
	}
}

type mockStore struct {
	create func(ctx context.Context, r Recording) error
	get    func(ctx context.Context, spaceID, id string) (Recording, error)
	list   func(ctx context.Context, spaceID string) ([]Recording, error)
}

func (m mockStore) Create(ctx context.Context, r Recording) error {
	if m.create != nil {
		return m.create(ctx, r)
	}
	return nil
}

func (m mockStore) Get(ctx context.Context, spaceID, id string) (Recording, error) {
	if m.get != nil {
		return m.get(ctx, spaceID, id)
	}
	return Recording{}, nil
}

func (m mockStore) List(ctx context.Context, spaceID string) ([]Recording, error) {
	if m.list != nil {
		return m.list(ctx, spaceID)
	}
	return nil, nil
}

func TestService_StoreAndAccessErrors(t *testing.T) {
	ctx := context.Background()
	accessErr := errors.New("access error")
	svcAccessErr := NewService(
		mockStore{},
		stubAccess{err: accessErr},
		stubPersonalSpace{spaceID: "space1"},
		quota.NewService(stubPlanResolver{plan: plans.Free}),
	)

	if _, err := svcAccessErr.ListRecordings(ctx, "space1", "u1"); !errors.Is(err, accessErr) {
		t.Fatalf("expected accessErr, got %v", err)
	}

	listErr := errors.New("list error")
	svcListErr := NewService(
		mockStore{
			list: func(ctx context.Context, spaceID string) ([]Recording, error) {
				return nil, listErr
			},
		},
		stubAccess{member: true},
		stubPersonalSpace{spaceID: "space1"},
		quota.NewService(stubPlanResolver{plan: plans.Free}),
	)

	if _, err := svcListErr.SaveRecording(ctx, "u1", []byte(validBundle)); !errors.Is(err, listErr) {
		t.Fatalf("expected listErr from SaveRecording, got %v", err)
	}
	if _, err := svcListErr.ListRecordings(ctx, "space1", "u1"); !errors.Is(err, listErr) {
		t.Fatalf("expected listErr from ListRecordings, got %v", err)
	}
	if _, err := svcListErr.RecordingsQuota(ctx, "space1"); !errors.Is(err, listErr) {
		t.Fatalf("expected listErr from RecordingsQuota, got %v", err)
	}

	createErr := errors.New("create error")
	svcCreateErr := NewService(
		mockStore{
			create: func(ctx context.Context, r Recording) error {
				return createErr
			},
		},
		stubAccess{member: true},
		stubPersonalSpace{spaceID: "space1"},
		quota.NewService(stubPlanResolver{plan: plans.Free}),
	)

	if _, err := svcCreateErr.SaveRecording(ctx, "u1", []byte(validBundle)); !errors.Is(err, createErr) {
		t.Fatalf("expected createErr from SaveRecording, got %v", err)
	}

	// parseBundleEnvelope non-object JSON error
	svcNormal, _ := newSvc(true)
	if _, err := svcNormal.SaveRecording(ctx, "u1", []byte("12345")); err == nil {
		t.Fatal("expected error for non-object JSON bundle, got nil")
	}
}

type customRecordingsReadTransaction struct {
	dal.ReadTransaction
	mockGet func(ctx context.Context, record record.Record) error
}

func (t customRecordingsReadTransaction) Get(ctx context.Context, record record.Record) error {
	if t.mockGet != nil {
		return t.mockGet(ctx, record)
	}
	return t.ReadTransaction.Get(ctx, record)
}

type customRecordingsReadwriteTransaction struct {
	dal.ReadwriteTransaction
	mockSet func(ctx context.Context, record record.Record) error
}

func (t customRecordingsReadwriteTransaction) Set(ctx context.Context, record record.Record) error {
	if t.mockSet != nil {
		return t.mockSet(ctx, record)
	}
	return t.ReadwriteTransaction.Set(ctx, record)
}

type customRecordingsDB struct {
	dal.DB
	mockReadonlyTx                  func(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error
	mockReadwriteTx                 func(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error
	mockExecuteQueryToRecordsReader func(ctx context.Context, query dal.Query) (dal.RecordsReader, error)
}

func (db customRecordingsDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
	if db.mockReadonlyTx != nil {
		return db.mockReadonlyTx(ctx, f, options...)
	}
	return db.DB.RunReadonlyTransaction(ctx, f, options...)
}

func (db customRecordingsDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	if db.mockReadwriteTx != nil {
		return db.mockReadwriteTx(ctx, f, options...)
	}
	return db.DB.RunReadwriteTransaction(ctx, f, options...)
}

func (db customRecordingsDB) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if db.mockExecuteQueryToRecordsReader != nil {
		return db.mockExecuteQueryToRecordsReader(ctx, query)
	}
	return db.DB.ExecuteQueryToRecordsReader(ctx, query)
}

func TestDalgoRecordingStore_Errors(t *testing.T) {
	ctx := context.Background()

	// 1. Create error
	writeErr := errors.New("write failed")
	cdb := customRecordingsDB{
		DB: newMemoryDB(),
		mockReadwriteTx: func(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
			return f(ctx, customRecordingsReadwriteTransaction{
				mockSet: func(ctx context.Context, record record.Record) error {
					return writeErr
				},
			})
		},
	}
	store := NewDalgoStore(cdb)
	if err := store.Create(ctx, Recording{SpaceID: "space1", ID: "rec1"}); !errors.Is(err, writeErr) {
		t.Fatalf("expected writeErr, got %v", err)
	}

	// 2. Get error
	readErr := errors.New("read failed")
	cdbGet := customRecordingsDB{
		DB: newMemoryDB(),
		mockReadonlyTx: func(ctx context.Context, f dal.ROTxWorker, options ...dal.TransactionOption) error {
			return f(ctx, customRecordingsReadTransaction{
				mockGet: func(ctx context.Context, record record.Record) error {
					return readErr
				},
			})
		},
	}
	storeGet := NewDalgoStore(cdbGet)
	if _, err := storeGet.Get(ctx, "space1", "rec1"); !errors.Is(err, readErr) {
		t.Fatalf("expected readErr, got %v", err)
	}

	// 3. List query error
	queryErr := errors.New("query failed")
	cdbList := customRecordingsDB{
		DB: newMemoryDB(),
		mockExecuteQueryToRecordsReader: func(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
			return nil, queryErr
		},
	}
	storeList := NewDalgoStore(cdbList)
	if _, err := storeList.List(ctx, "space1"); !errors.Is(err, queryErr) {
		t.Fatalf("expected queryErr, got %v", err)
	}
}
