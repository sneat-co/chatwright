package recordings

import (
	"context"
	"errors"

	"github.com/sneat-co/chatwright/recordings/dto4recordings"
)

// ErrRecordingNotFound is returned when a recording does not exist.
var ErrRecordingNotFound = errors.New("recordings: recording not found")

// Recording is a recording aggregate: its space, id and persisted body.
type Recording struct {
	SpaceID string
	ID      string
	Dbo     dto4recordings.ChatwrightRecordingDbo
}

// RecordingStore persists recording records. Mirrors renewon/backend's
// RenewalStore seam: production wires NewDalgoStore over a real dalgo.DB
// (dalgo2firestore in Sneat-Go); tests wire it over dalgo2memory.
type RecordingStore interface {
	Create(ctx context.Context, r Recording) error
	Get(ctx context.Context, spaceID, id string) (Recording, error)
	List(ctx context.Context, spaceID string) ([]Recording, error)
}
