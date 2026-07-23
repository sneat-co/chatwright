package dto4recordings

import (
	"testing"
	"time"

	"github.com/strongo/strongoapp/with"
)

func TestChatwrightRecordingDbo_Summary(t *testing.T) {
	createdAt := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	dbo := ChatwrightRecordingDbo{
		Title:     "Greetbot happy path",
		Format:    "https://chatwright.dev/formats/run-bundle/v1",
		Platform:  "telegram",
		SizeBytes: 1024,
		Bundle:    []byte(`{"format":"https://chatwright.dev/formats/run-bundle/v1"}`),
		CreatedFields: with.CreatedFields{
			CreatedAtField: with.CreatedAtField{CreatedAt: createdAt},
			CreatedByField: with.CreatedByField{CreatedBy: "u1"},
		},
	}

	summary := dbo.Summary("rec1")

	if summary.ID != "rec1" {
		t.Errorf("ID = %q, want rec1", summary.ID)
	}
	if summary.Title != dbo.Title {
		t.Errorf("Title = %q, want %q", summary.Title, dbo.Title)
	}
	if summary.Format != dbo.Format {
		t.Errorf("Format = %q, want %q", summary.Format, dbo.Format)
	}
	if summary.Platform != dbo.Platform {
		t.Errorf("Platform = %q, want %q", summary.Platform, dbo.Platform)
	}
	if summary.SizeBytes != dbo.SizeBytes {
		t.Errorf("SizeBytes = %d, want %d", summary.SizeBytes, dbo.SizeBytes)
	}
	if !summary.CreatedAt.Equal(createdAt) {
		t.Errorf("CreatedAt = %v, want %v", summary.CreatedAt, createdAt)
	}
	if summary.CreatedBy != "u1" {
		t.Errorf("CreatedBy = %q, want u1", summary.CreatedBy)
	}
}

func TestDefaultTitle(t *testing.T) {
	if DefaultTitle == "" {
		t.Fatal("DefaultTitle must not be empty")
	}
}
