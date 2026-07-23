// Package dto4recordings holds the Chatwright recording wire/persistence
// DTOs. Mirrors the dto4<module> packages used across the Sneat ecosystem's
// extension backends (e.g. github.com/sneat-co/renewon/backend's
// dto4renewon).
package dto4recordings

import (
	"time"

	"github.com/strongo/strongoapp/with"
)

// DefaultTitle is used when a saved run-bundle carries no title. The
// run-bundle v1 format (chatwright.dev/sdk's Metadata type) does not define
// a title field today, so — until a save request or a future format version
// supplies one — every recording gets this default.
const DefaultTitle = "Untitled recording"

// ChatwrightRecordingDbo is a saved Chatwright run-bundle recording,
// persisted at spaces/{spaceID}/ext/chatwright/recordings/{recordingID}.
//
// Chatwright Cloud treats the run bundle as an OPAQUE JSON document: it never
// parses or validates the full chatwright.dev/formats/run-bundle/v1 shape.
// Bundle carries that document's raw bytes verbatim; Title/Format/Platform
// are the handful of fields extracted from it at save time so a listing
// never needs to read the (possibly large) blob back.
type ChatwrightRecordingDbo struct {
	// Title is read from the bundle's metadata if present, else DefaultTitle.
	Title string `json:"title" firestore:"title"`

	// Format is the bundle's declared "format" field verbatim (expected to
	// start with the run-bundle v1 prefix — see recordings.FormatPrefix).
	Format string `json:"format" firestore:"format"`

	// Platform is the first run's platform (e.g. "telegram"), when the
	// bundle carries at least one run; empty otherwise. Chatwright Cloud does
	// not require or validate this — a bundle with no runs still saves.
	Platform string `json:"platform,omitempty" firestore:"platform,omitempty"`

	// SizeBytes is len(Bundle) at save time, recorded once so a listing can
	// show size without touching the blob.
	SizeBytes int `json:"sizeBytes" firestore:"sizeBytes"`

	// Bundle is the raw, opaque run-bundle JSON this recording persists,
	// stored as a Firestore bytes field (never as a decoded/nested map — the
	// format is not this module's schema to enforce, and a bytes field
	// avoids Firestore's per-field overhead and nested-map depth limit for
	// what can be an arbitrarily deep document).
	//
	// This carries a real "bundle" json tag (not "-") because dalgo's
	// in-memory test adapter round-trips a record's Data through
	// encoding/json to isolate reads from writes — a "-" tag would silently
	// drop Bundle in tests even though the production Firestore adapter
	// (which serializes via the "firestore" tag) would keep it. Handlers
	// never marshal this struct directly — see dto4recordings.RecordingSummary
	// for the metadata-only shape ListRecordings actually returns.
	Bundle []byte `json:"bundle,omitempty" firestore:"bundle"`

	with.CreatedFields
}

// RecordingSummary is the metadata-only projection ListRecordings returns —
// no bundle body, per Chatwright Cloud's list contract (spaceus members can
// list without pulling every recording's payload).
type RecordingSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Format    string    `json:"format"`
	Platform  string    `json:"platform,omitempty"`
	SizeBytes int       `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
	CreatedBy string    `json:"createdBy"`
}

// Summary builds this recording's metadata-only projection.
func (d *ChatwrightRecordingDbo) Summary(id string) RecordingSummary {
	return RecordingSummary{
		ID:        id,
		Title:     d.Title,
		Format:    d.Format,
		Platform:  d.Platform,
		SizeBytes: d.SizeBytes,
		CreatedAt: d.CreatedAt,
		CreatedBy: d.CreatedBy,
	}
}
