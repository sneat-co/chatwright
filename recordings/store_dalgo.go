package recordings

import (
	"context"
	"fmt"
	"reflect"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"

	"github.com/sneat-co/chatwright/recordings/const4recordings"
	"github.com/sneat-co/chatwright/recordings/dto4recordings"
)

const spacesCollection = "spaces"
const extCollection = "ext"

// moduleKey builds the dalgo key for spaces/{spaceID}/ext/chatwright — the
// parent every recording (and, in future, every other Chatwright Cloud
// record type) hangs off.
func moduleKey(spaceID string) *record.Key {
	space := record.NewKeyWithID(spacesCollection, spaceID)
	return record.NewKeyWithParentAndID(space, extCollection, const4recordings.ModuleID)
}

// recordingKey builds the dalgo key for
// spaces/{spaceID}/ext/chatwright/recordings/{id}.
func recordingKey(spaceID, id string) *record.Key {
	return record.NewKeyWithParentAndID(moduleKey(spaceID), const4recordings.RecordingsCollection, id)
}

// recordingsCollectionRef is the dalgo collection ref for a space's
// recordings, for List.
func recordingsCollectionRef(spaceID string) dal.CollectionRef {
	return dal.NewCollectionRef(const4recordings.RecordingsCollection, "", moduleKey(spaceID))
}

type dalgoStore struct{ db dal.DB }

// NewDalgoStore returns a RecordingStore backed by the given dalgo database
// (dalgo2memory for tests; a Firestore-backed dalgo DB in production, wired
// by the Sneat-Go host).
func NewDalgoStore(db dal.DB) RecordingStore { return &dalgoStore{db: db} }

func (s *dalgoStore) Create(ctx context.Context, r Recording) error {
	dbo := r.Dbo
	return s.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rec := record.NewRecordWithData(recordingKey(r.SpaceID, r.ID), &dbo)
		rec.SetError(nil) // mark data valid for write (dalgo2firestore reads record.Data())
		if err := tx.Set(ctx, rec); err != nil {
			return fmt.Errorf("failed to create recording: %w", err)
		}
		return nil
	})
}

func (s *dalgoStore) Get(ctx context.Context, spaceID, id string) (Recording, error) {
	var dbo dto4recordings.ChatwrightRecordingDbo
	err := s.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		rec := record.NewRecordWithData(recordingKey(spaceID, id), &dbo)
		if err := tx.Get(ctx, rec); err != nil {
			if record.IsNotFound(err) {
				return ErrRecordingNotFound
			}
			return fmt.Errorf("failed to read recording: %w", err)
		}
		return nil
	})
	if err != nil {
		return Recording{}, err
	}
	return Recording{SpaceID: spaceID, ID: id, Dbo: dbo}, nil
}

func (s *dalgoStore) List(ctx context.Context, spaceID string) ([]Recording, error) {
	q := dal.From(recordingsCollectionRef(spaceID)).NewQuery().
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4recordings.RecordingsCollection, reflect.String, new(dto4recordings.ChatwrightRecordingDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, s.db)
	if err != nil {
		return nil, fmt.Errorf("failed to list recordings: %w", err)
	}
	out := make([]Recording, 0, len(records))
	for _, rec := range records {
		id, _ := rec.Key().ID.(string)
		out = append(out, Recording{SpaceID: spaceID, ID: id, Dbo: *rec.Data().(*dto4recordings.ChatwrightRecordingDbo)})
	}
	return out, nil
}
