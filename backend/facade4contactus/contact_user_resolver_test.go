package facade4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

// TestContactUserResolver_ResolveContactUserID exercises
// facade4calendarius.FinancialAgreementContactUserResolver's contract from the
// contactus side: given a Space + contact, resolve the userID linked to that
// contact (set on ContactBrief.UserID by Invitus ClaimPersonalInvite), or ""
// when the contact is unclaimed / missing / in a different Space.
func TestContactUserResolver_ResolveContactUserID(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "unclaimed")

	now := time.Now()
	claimed := dal4contactus.NewContactEntry(testSpaceID, "claimed")
	claimed.Data.Type = briefs4contactus.ContactTypePerson
	claimed.Data.Status = dbmodels.StatusActive
	claimed.Data.Gender = dbmodels.GenderTypeOther
	claimed.Data.AgeGroup = dbmodels.AgeGroupUnknown
	claimed.Data.Names = &person.NameFields{FirstName: "Claimed"}
	claimed.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	claimed.Data.CreatedAt = now
	claimed.Data.CreatedBy = "seed"
	claimed.Data.UserID = "userABC" // set by Invitus ClaimPersonalInvite in production
	if err := claimed.Data.Validate(); err != nil {
		t.Fatalf("seed claimed contact invalid: %v", err)
	}
	insertContactAndBrief(t, db, claimed, &claimed.Data.ContactBrief)

	t.Run("claimed contact returns linked userID", func(t *testing.T) {
		var userID string
		err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			userID, err = ContactUserResolver{}.ResolveContactUserID(ctx, tx, testSpaceID, "claimed")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if userID != "userABC" {
			t.Errorf("userID=%q, want %q", userID, "userABC")
		}
	})

	t.Run("unclaimed contact returns empty userID", func(t *testing.T) {
		var userID string
		err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			userID, err = ContactUserResolver{}.ResolveContactUserID(ctx, tx, testSpaceID, "unclaimed")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if userID != "" {
			t.Errorf("userID=%q, want empty", userID)
		}
	})

	t.Run("missing contact returns empty userID, no error", func(t *testing.T) {
		var userID string
		err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			userID, err = ContactUserResolver{}.ResolveContactUserID(ctx, tx, testSpaceID, "missing")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if userID != "" {
			t.Errorf("userID=%q, want empty", userID)
		}
	})

	t.Run("foreign space returns empty userID, no error", func(t *testing.T) {
		var userID string
		err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
			userID, err = ContactUserResolver{}.ResolveContactUserID(ctx, tx, "otherSpace", "claimed")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if userID != "" {
			t.Errorf("userID=%q, want empty", userID)
		}
	})

	t.Run("get contact error returns wrapped error", func(t *testing.T) {
		reader := mockReadSession{
			getFunc: func(ctx context.Context, record record.Record) error {
				return errors.New("underlying get error")
			},
		}
		_, err := ContactUserResolver{}.ResolveContactUserID(ctx, reader, testSpaceID, "c1")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("record does not exist returns empty userID", func(t *testing.T) {
		reader := mockReadSession{
			getFunc: func(ctx context.Context, rec record.Record) error {
				rec.SetError(record.ErrRecordNotFound)
				return nil
			},
		}
		userID, err := ContactUserResolver{}.ResolveContactUserID(ctx, reader, testSpaceID, "c1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if userID != "" {
			t.Errorf("expected empty userID, got %q", userID)
		}
	})
}

type mockReadSession struct {
	dal.ReadSession
	getFunc func(ctx context.Context, record record.Record) error
}

func (m mockReadSession) Get(ctx context.Context, record record.Record) error {
	if m.getFunc != nil {
		return m.getFunc(ctx, record)
	}
	return nil
}

// GetMulti reads every record through getFunc: the resolver reads the contact
// and the Space's contactus record in one batch.
func (m mockReadSession) GetMulti(ctx context.Context, records []record.Record) error {
	for _, r := range records {
		if err := m.Get(ctx, r); err != nil {
			return err
		}
	}
	return nil
}
