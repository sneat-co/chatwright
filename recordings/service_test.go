package recordings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/adapters/dalgo2memory"
	"github.com/dal-go/dalgo/dal"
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

// newMemoryDB returns a strict in-memory dalgo database: a transaction cannot
// read after its first write, mirroring Firestore. Mirrors
// sneat-go-core/sneatcoretesting.NewMemoryDB without depending on it — this
// module stays independent of the Sneat-Go host (see package doc).
func newMemoryDB() dal.DB {
	return dalgo2memory.NewDB(dalgo2memory.WithNoReadsAfterWritesInTransaction())
}

func newSvc(member bool) (*Service, RecordingStore) {
	store := NewDalgoStore(newMemoryDB())
	return NewService(store, stubAccess{member: member}, stubPersonalSpace{spaceID: "personal-u1"}), store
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
	svc := NewService(store, stubAccess{member: true}, stubPersonalSpace{err: errors.New("boom")})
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
