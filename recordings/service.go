// Package recordings implements Chatwright Cloud's first feature: saving a
// Chatwright recording (a run-bundle JSON document — see
// https://chatwright.dev/formats/run-bundle/v1) into the saving user's
// personal space, and listing/reading a space's saved recordings.
//
// This package accepts every ambient dependency (identity verification,
// space membership, personal-space resolution, storage) as a narrow
// interface — see UserIdentity, SpaceAccess, PersonalSpaceResolver and
// RecordingStore — so it stays wirable over any host's own auth and data
// layer. The Sneat-Go host wires it over Firebase auth and Firestore; see
// this repo's README for the wiring contract.
package recordings

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	jsonv1 "encoding/json"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sneat-co/chatwright/plans"
	"github.com/sneat-co/chatwright/quota"
	"github.com/sneat-co/chatwright/recordings/dto4recordings"
	"github.com/strongo/strongoapp/with"
)

// FormatPrefix is the run-bundle format identifier prefix Chatwright Cloud
// accepts. chatwright.dev/sdk (the Chatwright SDK) owns the exact wire
// schema; this module only checks a saved bundle's "format" field starts
// with this prefix — it never parses the rest of the document. See
// parseBundleEnvelope.
const FormatPrefix = "https://chatwright.dev/formats/run-bundle/v1"

const (
	// MaxUploadBytes is the hard reject ceiling for a save request: nothing
	// this large is even worth attempting to store. See MaxStoredBundleBytes
	// for the real, much tighter, storage-safe cap that applies first for
	// anything MaxStoredBundleBytes < size <= MaxUploadBytes.
	MaxUploadBytes = 2 * 1024 * 1024 // 2 MiB

	// MaxStoredBundleBytes is the largest run-bundle this slice can safely
	// persist. A recording is stored as a single document
	// (spaces/{spaceID}/ext/chatwright/recordings/{id}), and Firestore caps a
	// single document at 1,048,576 bytes (1 MiB) including every field. 900
	// KiB leaves headroom for the small metadata fields stored alongside the
	// blob (title, format, timestamps, ...) and for Firestore's own
	// per-document encoding overhead.
	//
	// A recording over this cap is rejected with a clear error rather than
	// silently truncated or split across documents — splitting large
	// recordings (or moving the blob to external object storage) is tracked
	// as follow-up work; this slice is honest about not doing it yet. See
	// README.md.
	MaxStoredBundleBytes = 900 * 1024 // 900 KiB
)

// ErrNotSpaceMember is returned when the caller is not a member of the space
// it asked to read from.
var ErrNotSpaceMember = errors.New("recordings: not a member of the space")

// ErrRecordingTooLarge is returned when a save request's body exceeds
// MaxUploadBytes.
var ErrRecordingTooLarge = errors.New("recordings: recording exceeds the upload limit")

// ErrRecordingExceedsStorage is returned when a bundle is valid and under
// MaxUploadBytes but still too large for this slice's single-document
// storage — see MaxStoredBundleBytes.
var ErrRecordingExceedsStorage = errors.New("recordings: recording is too large for this slice")

// ErrInvalidBundle is returned when a save request's body is not valid JSON,
// or its "format" field does not start with FormatPrefix.
var ErrInvalidBundle = errors.New("recordings: invalid run-bundle")

// nowFunc is a seam so tests can pin createdAt.
var nowFunc = time.Now

// UserIdentity verifies a request's bearer token and returns the
// authenticated user id, or ("", false) for an absent/invalid token.
// Production (Sneat-Go) supplies the real Firebase-token adapter; tests pass
// a stub. Mirrors renewon/backend's and eventius's UserIdentity port.
type UserIdentity interface {
	UserID(ctx context.Context, bearerToken string) (userID string, ok bool)
}

// SpaceAccess reports whether a user is a member of a space. Used to guard
// ListRecordings and GetRecording. Mirrors renewon/backend's SpaceAccess
// port.
type SpaceAccess interface {
	IsMember(ctx context.Context, spaceID, userID string) (bool, error)
}

// PersonalSpaceResolver resolves the space id of a user's personal space —
// the destination SaveRecording always writes to in this slice (team-space
// sharing is next; see README.md). Every Sneat user already has a personal
// space created at sign-up, so implementations are expected to be a lookup,
// never a creation.
type PersonalSpaceResolver interface {
	PersonalSpaceID(ctx context.Context, userID string) (spaceID string, err error)
}

// QuotaGate gates a Cloud-limited feature against a space's plan quota, and
// builds the {feature, used, limit, plan} metadata block every limited
// response (success or 402) carries — see this repo's README "Wire
// contract" section. The quota package's Service implements this; it is
// accepted here as a narrow interface, mirroring this package's other
// ambient dependencies (UserIdentity, SpaceAccess, PersonalSpaceResolver).
type QuotaGate interface {
	// Check returns nil if currentCount is under feature's limit for
	// spaceID's plan, or a *quota.LimitError if it is at or over it.
	Check(ctx context.Context, spaceID string, feature plans.Feature, currentCount int) error
	// Metadata returns the quota metadata block for feature at
	// currentCount, for a success-path response.
	Metadata(ctx context.Context, spaceID string, feature plans.Feature, currentCount int) (quota.Metadata, error)
}

// Service applies authorization, validation, quota enforcement and metadata
// extraction over a RecordingStore.
type Service struct {
	store    RecordingStore
	access   SpaceAccess
	personal PersonalSpaceResolver
	quota    QuotaGate
}

// NewService wires a Service over a store, a space-access checker, a
// personal-space resolver and a quota gate.
func NewService(store RecordingStore, access SpaceAccess, personal PersonalSpaceResolver, quotaGate QuotaGate) *Service {
	return &Service{store: store, access: access, personal: personal, quota: quotaGate}
}

// SaveRecording validates bundleJSON and stores it as a new recording in
// userID's personal space (never a team space — see README.md's
// personal-space-first direction). Returns ErrRecordingTooLarge,
// ErrRecordingExceedsStorage or ErrInvalidBundle for a rejected upload.
func (s *Service) SaveRecording(ctx context.Context, userID string, bundleJSON []byte) (Recording, error) {
	if len(bundleJSON) > MaxUploadBytes {
		return Recording{}, ErrRecordingTooLarge
	}
	envelope, err := parseBundleEnvelope(bundleJSON)
	if err != nil {
		return Recording{}, err
	}
	if len(bundleJSON) > MaxStoredBundleBytes {
		return Recording{}, fmt.Errorf("%w: %d bytes exceeds the %d-byte single-recording cap", ErrRecordingExceedsStorage, len(bundleJSON), MaxStoredBundleBytes)
	}

	spaceID, err := s.personal.PersonalSpaceID(ctx, userID)
	if err != nil {
		return Recording{}, fmt.Errorf("resolve personal space: %w", err)
	}

	// TODO(composed-split): every saved recording counts against
	// plans.FeatureRecordingsSaved for now, regardless of provenance. Once
	// saved recordings carry a Composer-produced provenance field, split
	// Composer output into plans.FeatureRecordingsComposed's own counted
	// usage — see plans.FeatureRecordingsComposed and README.md.
	existing, err := s.store.List(ctx, spaceID)
	if err != nil {
		return Recording{}, fmt.Errorf("count existing recordings: %w", err)
	}
	if err := s.quota.Check(ctx, spaceID, plans.FeatureRecordingsSaved, len(existing)); err != nil {
		return Recording{}, err
	}

	dbo := dto4recordings.ChatwrightRecordingDbo{
		Title:     envelope.title(),
		Format:    envelope.Format,
		Platform:  envelope.platform(),
		SizeBytes: len(bundleJSON),
		Bundle:    append([]byte(nil), bundleJSON...),
	}
	dbo.CreatedFields = with.CreatedFields{
		CreatedAtField: with.CreatedAtField{CreatedAt: nowFunc()},
		CreatedByField: with.CreatedByField{CreatedBy: userID},
	}

	r := Recording{SpaceID: spaceID, ID: newRecordingID(), Dbo: dbo}
	if err := s.store.Create(ctx, r); err != nil {
		return Recording{}, err
	}
	return r, nil
}

// ListRecordings returns metadata for every recording in spaceID, for a
// caller who is a member of that space. Bundle bodies are never read into
// the response — see dto4recordings.RecordingSummary.
func (s *Service) ListRecordings(ctx context.Context, spaceID, userID string) ([]dto4recordings.RecordingSummary, error) {
	if err := s.requireMember(ctx, spaceID, userID); err != nil {
		return nil, err
	}
	recs, err := s.store.List(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	out := make([]dto4recordings.RecordingSummary, 0, len(recs))
	for _, r := range recs {
		out = append(out, r.Dbo.Summary(r.ID))
	}
	return out, nil
}

// GetRecording returns the full recording, including its bundle, for a
// space member.
func (s *Service) GetRecording(ctx context.Context, spaceID, id, userID string) (Recording, error) {
	if err := s.requireMember(ctx, spaceID, userID); err != nil {
		return Recording{}, err
	}
	return s.store.Get(ctx, spaceID, id)
}

// RecordingsQuota returns spaceID's current recordings.saved quota
// metadata: how many recordings are saved right now against the space's
// plan limit. Called after a successful SaveRecording (so "used" reflects
// the just-saved recording) and by ListRecordings callers (so a client can
// render the sell-at-the-limit counter without attempting a save) — see
// README.md's "Wire contract" section.
//
// Callers must already have authorized spaceID (e.g. via ListRecordings or
// a successful SaveRecording) — this helper performs no membership check
// of its own.
//
// TODO(composed-split): counts every saved recording — see the TODO in
// SaveRecording.
func (s *Service) RecordingsQuota(ctx context.Context, spaceID string) (quota.Metadata, error) {
	existing, err := s.store.List(ctx, spaceID)
	if err != nil {
		return quota.Metadata{}, fmt.Errorf("count existing recordings: %w", err)
	}
	return s.quota.Metadata(ctx, spaceID, plans.FeatureRecordingsSaved, len(existing))
}

func (s *Service) requireMember(ctx context.Context, spaceID, userID string) error {
	ok, err := s.access.IsMember(ctx, spaceID, userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotSpaceMember
	}
	return nil
}

func newRecordingID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// bundleEnvelope is the minimal shape this module reads from a run-bundle to
// extract save-time metadata. It intentionally does NOT model the full
// run-bundle wire format — chatwright.dev/sdk owns that. Chatwright Cloud
// treats a saved recording as an opaque JSON document plus these few
// extracted fields, so it never needs to track the sdk's schema.
type bundleEnvelope struct {
	Format   string `json:"format"`
	Metadata struct {
		// Title is not part of the run-bundle v1 schema today (see
		// chatwright.dev/sdk's Metadata type) — read defensively in case a
		// future format version adds one. See (bundleEnvelope).title.
		Title string `json:"title"`
	} `json:"metadata"`
	Runs []struct {
		Platform string `json:"platform"`
	} `json:"runs"`
}

// parseBundleEnvelope validates that bundleJSON is well-formed JSON whose
// "format" field starts with FormatPrefix, and decodes the handful of fields
// SaveRecording extracts. It never validates anything else about the
// document's shape — see this package's doc comment.
func parseBundleEnvelope(bundleJSON []byte) (bundleEnvelope, error) {
	if !jsonv1.Valid(bundleJSON) {
		return bundleEnvelope{}, fmt.Errorf("%w: not valid JSON", ErrInvalidBundle)
	}
	var env bundleEnvelope
	if err := json.Unmarshal(bundleJSON, &env, jsonv1.DefaultOptionsV1()); err != nil {
		return bundleEnvelope{}, fmt.Errorf("%w: %v", ErrInvalidBundle, err)
	}
	if !strings.HasPrefix(env.Format, FormatPrefix) {
		return bundleEnvelope{}, fmt.Errorf("%w: \"format\" must start with %q, got %q", ErrInvalidBundle, FormatPrefix, env.Format)
	}
	return env, nil
}

func (e bundleEnvelope) title() string {
	if t := strings.TrimSpace(e.Metadata.Title); t != "" {
		return t
	}
	return dto4recordings.DefaultTitle
}

func (e bundleEnvelope) platform() string {
	if len(e.Runs) == 0 {
		return ""
	}
	return e.Runs[0].Platform
}
