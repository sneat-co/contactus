package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/entityreferences"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

func TestEntityReferenceValidatorChecksContactRecords(t *testing.T) {
	ctx, db := sneatcoretesting.ContextWithMemoryDB(context.Background())
	space := coretypes.SpaceID("space1")
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4contactus.NewContactKey(space, "contact1"), map[string]any{"title": "Contact"}))
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return EntityReferenceValidator{}.ValidateExisting(ctx, tx, entityreferences.ValidationRequest{SpaceID: space, IDs: []string{"contact1"}})
	}); err != nil {
		t.Fatal(err)
	}
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return EntityReferenceValidator{}.ValidateExisting(ctx, tx, entityreferences.ValidationRequest{SpaceID: space, IDs: []string{"missing"}})
	})
	if !errors.Is(err, entityreferences.ErrReferenceNotFound) {
		t.Fatalf("err=%v", err)
	}
	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return EntityReferenceValidator{}.ValidateExisting(ctx, tx, entityreferences.ValidationRequest{SpaceID: "otherSpace", IDs: []string{"contact1"}})
	})
	if !errors.Is(err, entityreferences.ErrReferenceNotFound) {
		t.Fatalf("foreign Space reference err=%v", err)
	}

	t.Run("invalid validation request fails validation", func(t *testing.T) {
		err := EntityReferenceValidator{}.ValidateExisting(ctx, db, entityreferences.ValidationRequest{})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("non alphanumeric id returns error", func(t *testing.T) {
		err := EntityReferenceValidator{}.ValidateExisting(ctx, db, entityreferences.ValidationRequest{
			SpaceID: space,
			IDs:     []string{"contact-with-hyphens"},
		})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("empty ids returns nil", func(t *testing.T) {
		err := EntityReferenceValidator{}.ValidateExisting(ctx, db, entityreferences.ValidationRequest{
			SpaceID: space,
			IDs:     []string{},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("reader GetMulti error returns error", func(t *testing.T) {
		reader := mockMultiReader{getMultiErr: errors.New("getmulti failure")}
		err := EntityReferenceValidator{}.ValidateExisting(ctx, reader, entityreferences.ValidationRequest{
			SpaceID: space,
			IDs:     []string{"contact1"},
		})
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

type mockMultiReader struct {
	dal.ReadSession
	getMultiErr error
}

func (m mockMultiReader) GetMulti(ctx context.Context, records []record.Record) error {
	if m.getMultiErr != nil {
		return m.getMultiErr
	}
	return nil
}
