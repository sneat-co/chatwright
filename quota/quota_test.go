package quota

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/sneat-co/chatwright/plans"
)

type fixedResolver struct {
	plan plans.Plan
}

func (r fixedResolver) Plan(context.Context, string) (plans.Plan, error) {
	return r.plan, nil
}

type erroringResolver struct{ err error }

func (r erroringResolver) Plan(context.Context, string) (plans.Plan, error) {
	return "", r.err
}

func TestCheck_UnderLimit_Allowed(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Free})
	limit, _ := plans.Quota(plans.Free, plans.FeatureRecordingsSaved)
	if err := svc.Check(context.Background(), "space1", plans.FeatureRecordingsSaved, limit-1); err != nil {
		t.Fatalf("expected allowed under the limit, got %v", err)
	}
}

func TestCheck_AtLimit_ReturnsLimitError(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Free})
	limit, _ := plans.Quota(plans.Free, plans.FeatureRecordingsSaved)

	err := svc.Check(context.Background(), "space1", plans.FeatureRecordingsSaved, limit)
	var limitErr *LimitError
	if !errors.As(err, &limitErr) {
		t.Fatalf("expected a *LimitError at the limit, got %v", err)
	}
	if limitErr.Feature != plans.FeatureRecordingsSaved {
		t.Errorf("feature = %q, want %q", limitErr.Feature, plans.FeatureRecordingsSaved)
	}
	if limitErr.Used != limit {
		t.Errorf("used = %d, want %d", limitErr.Used, limit)
	}
	if limitErr.Limit != limit {
		t.Errorf("limit = %d, want %d", limitErr.Limit, limit)
	}
	if limitErr.Plan != plans.Free {
		t.Errorf("plan = %q, want %q", limitErr.Plan, plans.Free)
	}
}

func TestCheck_OverLimit_ReturnsLimitError(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Free})
	limit, _ := plans.Quota(plans.Free, plans.FeatureRecordingsSaved)

	err := svc.Check(context.Background(), "space1", plans.FeatureRecordingsSaved, limit+5)
	var limitErr *LimitError
	if !errors.As(err, &limitErr) {
		t.Fatalf("expected a *LimitError over the limit, got %v", err)
	}
}

func TestCheck_Enterprise_Unlimited(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Enterprise})
	// A count far beyond any finite plan's limit must still pass.
	if err := svc.Check(context.Background(), "space1", plans.FeatureRecordingsSaved, 1_000_000); err != nil {
		t.Fatalf("expected Enterprise to never be gated, got %v", err)
	}
}

func TestCheck_UndefinedFeature_FailsClosed(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Free})
	err := svc.Check(context.Background(), "space1", plans.Feature("bogus.feature"), 0)
	var limitErr *LimitError
	if !errors.As(err, &limitErr) {
		t.Fatalf("expected a *LimitError for an undefined (plan, feature) pair, got %v", err)
	}
	if limitErr.Limit != 0 {
		t.Errorf("limit = %d, want 0 for an undefined feature", limitErr.Limit)
	}
}

func TestCheck_ResolverError_Propagates(t *testing.T) {
	svc := NewService(erroringResolver{err: errors.New("boom")})
	err := svc.Check(context.Background(), "space1", plans.FeatureRecordingsSaved, 0)
	if err == nil {
		t.Fatal("expected an error when plan resolution fails")
	}
	var limitErr *LimitError
	if errors.As(err, &limitErr) {
		t.Fatal("a resolver error must not be reported as a *LimitError")
	}
}

func TestMetadata_UnderLimit(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Team})
	meta, err := svc.Metadata(context.Background(), "space1", plans.FeatureRecordingsSaved, 3)
	if err != nil {
		t.Fatalf("Metadata: %v", err)
	}
	limit, _ := plans.Quota(plans.Team, plans.FeatureRecordingsSaved)
	want := Metadata{Feature: plans.FeatureRecordingsSaved, Used: 3, Limit: limit, Plan: plans.Team}
	if meta != want {
		t.Fatalf("Metadata = %+v, want %+v", meta, want)
	}
}

func TestMetadata_Enterprise_ReportsUnlimitedSentinel(t *testing.T) {
	svc := NewService(fixedResolver{plan: plans.Enterprise})
	meta, err := svc.Metadata(context.Background(), "space1", plans.FeatureRecordingsSaved, 999)
	if err != nil {
		t.Fatalf("Metadata: %v", err)
	}
	if meta.Limit != plans.Unlimited {
		t.Fatalf("limit = %d, want plans.Unlimited (%d)", meta.Limit, plans.Unlimited)
	}
}

// TestLimitError_Body_WireShape pins the exact wire contract this repo's
// README documents for a limit_reached response.
func TestLimitError_Body_WireShape(t *testing.T) {
	limitErr := &LimitError{
		Feature: plans.FeatureRecordingsSaved,
		Used:    10,
		Limit:   10,
		Plan:    plans.Free,
	}
	got := limitErr.Body()
	want := map[string]any{
		"code":       "limit_reached",
		"feature":    "recordings.saved",
		"used":       10,
		"limit":      10,
		"plan":       "free",
		"upgradeUrl": "https://chatwright.dev/pricing",
	}
	if len(got) != len(want) {
		t.Fatalf("Body() has %d fields, want %d: %v", len(got), len(want), got)
	}
	for k, wantV := range want {
		if gotV := got[k]; gotV != wantV {
			t.Errorf("Body()[%q] = %v, want %v", k, gotV, wantV)
		}
	}
}

func TestWriteLimitError_HTTP402ExactJSON(t *testing.T) {
	limitErr := &LimitError{
		Feature: plans.FeatureRecordingsSaved,
		Used:    10,
		Limit:   10,
		Plan:    plans.Free,
	}
	rec := httptest.NewRecorder()
	WriteLimitError(rec, limitErr)

	if rec.Code != 402 {
		t.Fatalf("status = %d, want 402", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := map[string]any{
		"code":       "limit_reached",
		"feature":    "recordings.saved",
		"used":       float64(10),
		"limit":      float64(10),
		"plan":       "free",
		"upgradeUrl": "https://chatwright.dev/pricing",
	}
	if len(body) != len(want) {
		t.Fatalf("response has %d fields, want %d: %v", len(body), len(want), body)
	}
	for k, wantV := range want {
		if gotV := body[k]; gotV != wantV {
			t.Errorf("body[%q] = %v, want %v", k, gotV, wantV)
		}
	}
}

func TestLimitError_Error(t *testing.T) {
	limitErr := &LimitError{
		Feature: plans.FeatureRecordingsSaved,
		Used:    10,
		Limit:   10,
		Plan:    plans.Free,
	}
	want := "quota: recordings.saved limit reached for plan free (10/10)"
	if got := limitErr.Error(); got != want {
		t.Errorf("limitErr.Error() = %q, want %q", got, want)
	}
}

type failingResolver struct{}

func (failingResolver) Plan(_ context.Context, _ string) (plans.Plan, error) {
	return "", errors.New("resolver error")
}

func TestService_Metadata_ResolverError(t *testing.T) {
	svc := NewService(failingResolver{})
	_, err := svc.Metadata(context.Background(), "space1", plans.FeatureRecordingsSaved, 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
