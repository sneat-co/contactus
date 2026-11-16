package facade4contactus

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

const currentOwnerSpace coretypes.SpaceID = "personal1"

func TestCurrentSpaceOwnerRejectsSplitAuthoritySource(t *testing.T) {
	db := currentOwnerFixture(t)
	require.NoError(t, db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		session := &currentOwnerSession{ReadTransaction: tx, mutate: func(rec record.Record) {
			if contact, ok := rec.Data().(*dbo4contactus.ContactDbo); ok {
				contact.UserID = "another"
			}
		}}
		owner, err := IsCurrentSpaceOwner(ctx, session, currentOwnerSpace, "owner")
		require.False(t, owner)
		require.ErrorIs(t, err, facade.ErrForbidden)
		return nil
	}))
}

func currentOwnerFixture(t *testing.T) dal.DB {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	space := dbo4spaceus.NewSpaceEntry(currentOwnerSpace)
	space.Data.Type, space.Data.Status = coretypes.SpaceTypePersonal, dbmodels.StatusActive
	space.Data.UserIDs = []string{"owner"}
	space.Data.CreatedBy, space.Data.CreatedAt = "owner", now
	space.Data.UpdatedBy, space.Data.UpdatedAt, space.Data.Version = "owner", now, 1
	user := dbo4userus.NewUserEntry("owner")
	user.Data.Type, user.Data.Status = briefs4contactus.ContactTypePerson, dbmodels.StatusActive
	user.Data.Names = &person.NameFields{FirstName: "Owner"}
	user.Data.Gender, user.Data.AgeGroup, user.Data.CountryID = "unknown", "unknown", with.UnknownCountryID
	user.Data.CreatedAt, user.Data.CreatedBy = now, "owner"
	user.Data.Created = dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}}
	user.Data.SetSpaceBrief(currentOwnerSpace, &dbo4userus.UserSpaceBrief{
		SpaceBrief: space.Data.SpaceBrief, UserContactID: "contact1", Roles: []string{const4contactus.SpaceMemberRoleOwner},
	})
	contact := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Names: &person.NameFields{FirstName: "Owner"}}
	contact.UserID, contact.Roles = "owner", []string{const4contactus.SpaceMemberRoleOwner}
	contactDoc := dal4contactus.NewContactEntry(currentOwnerSpace, "contact1")
	contactDoc.Data.ContactBrief = *contact
	contactDoc.Data.Status = dbmodels.StatusActive
	contactDoc.Data.Gender, contactDoc.Data.AgeGroup = "unknown", "unknown"
	contactDoc.Data.CountryID = with.UnknownCountryID
	contactDoc.Data.CreatedAt, contactDoc.Data.CreatedBy = now, "owner"
	contactDoc.Data.RelatedIDs = []string{"-"}
	contactDoc.Data.IncreaseVersion(now, "owner")
	entry := dal4contactus.NewContactusSpaceEntry(currentOwnerSpace)
	entry.Data.Contacts = map[string]*briefs4contactus.ContactBrief{"contact1": contact}
	if err := space.Data.Validate(); err != nil {
		t.Fatal("invalid Space fixture", err)
	}
	if err := user.Data.Validate(); err != nil {
		t.Fatal("invalid user fixture", err)
	}
	if err := entry.Data.Validate(); err != nil {
		t.Fatal("invalid Contactus fixture", err)
	}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		for _, rec := range []record.Record{space.Record, user.Record, entry.Record, contactDoc.Record} {
			if err := tx.Set(ctx, rec); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return db
}

type currentOwnerSession struct {
	dal.ReadTransaction
	reads            int
	mutate           func(record.Record)
	failCollection   string
	failure          error
	absentCollection string
	absentRecord     record.Record
}

func (s *currentOwnerSession) Get(ctx context.Context, rec record.Record) error {
	s.reads++
	if rec.Key().Collection() == s.absentCollection {
		s.absentRecord = rec.SetError(record.ErrRecordNotFound)
		return nil
	}
	if rec.Key().Collection() == s.failCollection {
		return s.failure
	}
	if err := s.ReadTransaction.Get(ctx, rec); err != nil {
		return err
	}
	if s.mutate != nil {
		s.mutate(rec)
	}
	return nil
}

func (s *currentOwnerSession) GetMulti(ctx context.Context, records []record.Record) error {
	for _, rec := range records {
		if err := s.Get(ctx, rec); err != nil {
			return err
		}
	}
	return nil
}

func TestCurrentSpaceOwnerCanonicalContactJoin(t *testing.T) {
	for _, name := range []string{"owner", "duplicate-uid", "wrong-contact-id", "wrong-uid", "owner-excluded", "owner-exmember", "admin", "creator", "nil-contact", "malformed-contact", "malformed-contact-id", "empty-contact-id", "canonical-excluded", "canonical-exmember", "merged-user", "inactive-user", "missing-membership", "invalid-space", "invalid-user"} {
		t.Run(name, func(t *testing.T) {
			db := currentOwnerFixture(t)
			err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
				session := &currentOwnerSession{ReadTransaction: tx, mutate: func(rec record.Record) {
					switch data := rec.Data().(type) {
					case *dbo4contactus.ContactusSpaceDbo:
						contact := data.Contacts["contact1"]
						switch name {
						case "duplicate-uid":
							duplicate := *contact
							data.Contacts["contact2"] = &duplicate
						case "wrong-contact-id":
							data.Contacts["contact2"] = contact
							delete(data.Contacts, "contact1")
						case "wrong-uid":
							contact.UserID = "other"
						case "owner-excluded":
							contact.Roles = append(contact.Roles, const4contactus.SpaceMemberRoleExcluded)
						case "owner-exmember":
							contact.Roles = append(contact.Roles, const4contactus.SpaceMemberRoleExMember)
						case "admin":
							contact.Roles = []string{const4contactus.SpaceMemberRoleAdmin}
						case "creator":
							contact.Roles = []string{const4contactus.SpaceMemberRoleCreator}
						case "nil-contact":
							data.Contacts["contact2"] = nil
						case "malformed-contact":
							contact.Type = "invalid"
						case "malformed-contact-id":
							data.Contacts["bad/id"] = contact
							delete(data.Contacts, "contact1")
						}
					case *dbo4userus.UserDbo:
						brief := data.Spaces[string(currentOwnerSpace)]
						switch name {
						case "empty-contact-id":
							brief.UserContactID = ""
						case "canonical-excluded":
							brief.Roles = append(brief.Roles, const4contactus.SpaceMemberRoleExcluded)
						case "canonical-exmember":
							brief.Roles = append(brief.Roles, const4contactus.SpaceMemberRoleExMember)
						case "merged-user":
							data.MergedIntoUserID = "other"
						case "inactive-user":
							data.Status = dbmodels.StatusArchived
						case "missing-membership":
							data.SpaceIDs = nil
						case "invalid-user":
							data.Type = "invalid"
						}
					case *dbo4spaceus.SpaceDbo:
						if name == "invalid-space" {
							data.Type = "invalid"
						}
					}
				}}
				ok, err := IsCurrentSpaceOwner(ctx, session, currentOwnerSpace, "owner")
				if err != nil || ok != (name == "owner") {
					t.Fatal(name, ok, err)
				}
				if name == "owner" && session.reads != 4 {
					t.Fatal("reads escaped supplied session", session.reads)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCurrentSpaceOwnerReadFailuresAndInputs(t *testing.T) {
	db := currentOwnerFixture(t)
	failure := errors.New("caller session storage failure")
	for _, collection := range []string{"users", "spaces", "ext"} {
		for _, missing := range []bool{false, true} {
			want := failure
			if missing {
				want = record.ErrRecordNotFound
			}
			if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
				session := &currentOwnerSession{ReadTransaction: tx, failCollection: collection, failure: want}
				ok, err := IsCurrentSpaceOwner(ctx, session, currentOwnerSpace, "owner")
				if ok || (missing && err != nil) || (!missing && !errors.Is(err, failure)) {
					t.Fatal(collection, missing, ok, err)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, space := range []coretypes.SpaceID{"", "bad/id"} {
		if ok, err := IsCurrentSpaceOwner(context.Background(), db, space, "owner"); ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	if ok, err := IsCurrentSpaceOwner(context.Background(), nil, currentOwnerSpace, "owner"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := IsCurrentSpaceOwner(context.Background(), db, currentOwnerSpace, ""); ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestCurrentSpaceOwnerRechecksCallerCallbackAuthority(t *testing.T) {
	for _, removal := range []string{"contact", "canonical-contact", "home", "user", "membership", "two-homes"} {
		t.Run(removal, func(t *testing.T) {
			db := currentOwnerFixture(t)
			for callback := 0; callback < 2; callback++ {
				allowed := false
				err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
					session := &currentOwnerSession{ReadTransaction: tx, mutate: func(rec record.Record) {
						if callback == 0 {
							return
						}
						switch data := rec.Data().(type) {
						case *dbo4contactus.ContactusSpaceDbo:
							if removal == "contact" {
								data.Contacts = nil
							}
						case *dbo4userus.UserDbo:
							switch removal {
							case "canonical-contact":
								data.Spaces[string(currentOwnerSpace)].UserContactID = "changed"
							case "user":
								data.MergedIntoUserID = "other"
							case "membership":
								data.SpaceIDs = nil
							case "two-homes":
								brief := *data.Spaces[string(currentOwnerSpace)]
								data.SetSpaceBrief("personal2", &brief)
							}
						case *dbo4spaceus.SpaceDbo:
							if removal == "home" {
								data.Status = dbmodels.StatusArchived
							}
						}
					}}
					// Existing Core remains the complete personal-home authority.
					if err := facade4spaceus.VerifyPersonalSpaceOwner(ctx, session, "owner", currentOwnerSpace); err != nil {
						return nil
					}
					ok, err := IsCurrentSpaceOwner(ctx, session, currentOwnerSpace, "owner")
					if err != nil {
						return err
					}
					allowed = ok
					return nil
				})
				if err != nil || allowed != (callback == 0) {
					t.Fatal(callback, allowed, err)
				}
			}
		})
	}
}

func TestCurrentSpaceOwnerMissingContactusRecordWithoutReadError(t *testing.T) {
	db := currentOwnerFixture(t)
	if err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		// A reader may mark a record not found while returning no session
		// error. An allocated data envelope alone still starts as present.
		session := &currentOwnerSession{ReadTransaction: tx, absentCollection: "ext"}
		ok, err := IsCurrentSpaceOwner(ctx, session, currentOwnerSpace, "owner")
		if ok || err != nil {
			t.Fatal("absent Contactus state granted ownership", ok, err)
		}
		if session.absentRecord == nil || session.absentRecord.Exists() {
			t.Fatal("fixture did not report an absent Contactus record")
		}
		if session.reads != 3 {
			t.Fatal("absence was not checked through the supplied session", session.reads)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
