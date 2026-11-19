package facade4contactus

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

const guestUserID = "guest1"

// seedUserContact inserts a contact bound to userID (doc + brief) with the
// given status and roles.
func seedUserContact(t *testing.T, db dal.DB, contactID, userID, status string, roles ...string) {
	t.Helper()
	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	contact.Data.Type = briefs4contactus.ContactTypePerson
	contact.Data.Status = status
	contact.Data.UserID = userID
	contact.Data.Gender = dbmodels.GenderUnknown
	contact.Data.AgeGroup = dbmodels.AgeGroupUnknown
	contact.Data.Names = &person.NameFields{FirstName: "Seed" + contactID}
	contact.Data.Roles = roles
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.CreatedAt = time.Now()
	contact.Data.CreatedBy = "seed"
	if err := contact.Data.Validate(); err != nil {
		t.Fatalf("seed contact invalid: %v", err)
	}
	insertContactAndBrief(t, db, contact, &contact.Data.ContactBrief)
}

func readContactusModule(t *testing.T, db dal.DB) dal4contactus.ContactusSpaceEntry {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	if err := db.Get(context.Background(), module.Record); err != nil {
		t.Fatalf("failed to read contactus module: %v", err)
	}
	return module
}

func TestEnsureNonMemberUserContact_InvalidInput(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		spaceID coretypes.SpaceID
		userID  string
		title   string
	}{
		"empty space":    {spaceID: "", userID: guestUserID},
		"empty user":     {spaceID: testSpaceID, userID: ""},
		"bad user":       {spaceID: testSpaceID, userID: "a-b"},
		"title too long": {spaceID: testSpaceID, userID: guestUserID, title: strings.Repeat("é", MaxNonMemberContactTitleLength+1)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := EnsureNonMemberUserContact(ctx, tc.spaceID, tc.userID, tc.title); !errors.Is(err, facade.ErrBadRequest) {
				t.Fatalf("expected ErrBadRequest, got %v", err)
			}
		})
	}
}

func TestEnsureNonMemberUserContact_NoDB(t *testing.T) {
	dbErr := errors.New("no db")
	ctx := facade.WithSneatDBProvider(context.Background(), func(context.Context) (dal.DB, error) { return nil, dbErr })
	if _, err := EnsureNonMemberUserContact(ctx, testSpaceID, guestUserID, "Ann"); !errors.Is(err, dbErr) {
		t.Fatalf("expected db error, got %v", err)
	}
}

func TestEnsureNonMemberUserContact_CreatesNonMemberAndIsIdempotent(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedUserContact(t, db, "owner", testUserID, dbmodels.StatusActive, const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner)
	writeExtensionOwnedBriefField(t, db, "owner", map[string]any{"flag": true})

	contactID, err := EnsureNonMemberUserContact(ctx, testSpaceID, guestUserID, "  Ann Guest  ")
	if err != nil {
		t.Fatalf("EnsureNonMemberUserContact() error: %v", err)
	}

	contact := dal4contactus.NewContactEntry(testSpaceID, contactID)
	if err = db.Get(context.Background(), contact.Record); err != nil {
		t.Fatalf("failed to read created contact: %v", err)
	}
	d := contact.Data
	if d.UserID != guestUserID || d.Status != dbmodels.StatusActive || d.CreatedBy != guestUserID ||
		d.Type != briefs4contactus.ContactTypePerson || d.Title != "Ann Guest" || d.Names.FullName != "Ann Guest" {
		t.Fatalf("unexpected contact doc: %+v", d)
	}
	if !nonMemberRoles(d.Roles) || d.Joined {
		t.Fatalf("created contact must carry no member roles and not be joined: roles=%v joined=%v", d.Roles, d.Joined)
	}

	module := readContactusModule(t, db)
	brief := module.Data.Contacts[contactID]
	if brief == nil || brief.UserID != guestUserID || !nonMemberRoles(brief.Roles) {
		t.Fatalf("unexpected brief: %+v", brief)
	}
	raw := readRawContactusSpaceModule(t, db)
	if _, ok := raw["contacts"].(map[string]any)["owner"].(map[string]any)["ext"]; !ok {
		t.Fatal("other contact's extension-owned brief field was clobbered")
	}

	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	if err = db.Get(context.Background(), space.Record); err != nil {
		t.Fatalf("failed to read space: %v", err)
	}
	if !reflect.DeepEqual(space.Data.UserIDs, []string{testUserID}) {
		t.Fatalf("space.UserIDs changed: %v", space.Data.UserIDs)
	}

	// Calendarius-style identity query: exactly one doc by userID.
	var ids []string
	if err = db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) (err error) {
		ids, err = contactIDsByUserID(ctx, tx, testSpaceID, guestUserID)
		return err
	}); err != nil || !reflect.DeepEqual(ids, []string{contactID}) {
		t.Fatalf("contacts by userID = %v, %v", ids, err)
	}

	again, err := EnsureNonMemberUserContact(ctx, testSpaceID, guestUserID, "Other title")
	if err != nil || again != contactID {
		t.Fatalf("second call = %q, %v; want %q", again, err, contactID)
	}
	if n := len(readContactusModule(t, db).Data.Contacts); n != 2 {
		t.Fatalf("expected 2 briefs after idempotent call, got %d", n)
	}
}

func nonMemberRoles(roles []string) bool {
	for _, r := range roles {
		switch r {
		case const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner,
			const4contactus.SpaceMemberRoleAdmin, const4contactus.SpaceMemberRoleContributor,
			const4contactus.SpaceMemberRoleExcluded, const4contactus.SpaceMemberRoleExMember:
			return false
		}
	}
	return true
}

func TestEnsureNonMemberUserContact_CreatesModuleAndDefaultTitle(t *testing.T) {
	ctx, db := newTestDBWithSpace(t)
	contactID, err := EnsureNonMemberUserContact(ctx, testSpaceID, guestUserID, "   ")
	if err != nil {
		t.Fatalf("EnsureNonMemberUserContact() error: %v", err)
	}
	brief := readContactusModule(t, db).Data.Contacts[contactID]
	if brief == nil || brief.Title != defaultNonMemberContactTitle || brief.UserID != guestUserID {
		t.Fatalf("unexpected brief: %+v", brief)
	}
}

func TestEnsureNonMemberUserContact_ReturnsExistingMember(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedUserContact(t, db, "owner", testUserID, dbmodels.StatusActive, const4contactus.SpaceMemberRoleMember)
	contactID, err := EnsureNonMemberUserContact(ctx, testSpaceID, testUserID, "")
	if err != nil || contactID != "owner" {
		t.Fatalf("got %q, %v; want owner", contactID, err)
	}
}

func TestEnsureNonMemberUserContact_Conflicts(t *testing.T) {
	for name, seed := range map[string]func(t *testing.T, db dal.DB){
		"duplicate briefs": func(t *testing.T, db dal.DB) {
			seedUserContact(t, db, "a", guestUserID, dbmodels.StatusActive)
			seedUserContact(t, db, "b", guestUserID, dbmodels.StatusActive)
		},
		"inactive doc": func(t *testing.T, db dal.DB) {
			seedUserContact(t, db, "a", guestUserID, dbmodels.StatusArchived)
		},
		"brief without matching doc": func(t *testing.T, db dal.DB) {
			seedUserContact(t, db, "a", "someoneelse", dbmodels.StatusActive)
			moduleKey := dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID)
			if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, moduleKey, []update.Update{update.ByFieldPath([]string{"contacts", "a", "userID"}, guestUserID)})
			}); err != nil {
				t.Fatal(err)
			}
		},
		"doc without brief": func(t *testing.T, db dal.DB) {
			seedUserContact(t, db, "a", guestUserID, dbmodels.StatusActive)
			moduleKey := dbo4spaceus.NewSpaceModuleKey(testSpaceID, const4contactus.ExtensionID)
			if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				return tx.Update(ctx, moduleKey, []update.Update{update.ByFieldPath([]string{"contacts", "a", "userID"}, "someoneelse")})
			}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, db := newTestDBWithSpace(t)
			seed(t, db)
			if _, err := EnsureNonMemberUserContact(ctx, testSpaceID, guestUserID, "Ann"); !errors.Is(err, ErrNonMemberUserContactConflict) {
				t.Fatalf("expected conflict, got %v", err)
			}
		})
	}
}

func TestEnsureNonMemberUserContact_SpaceMissing(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t)
	if _, err := EnsureNonMemberUserContact(ctx, "otherspace", guestUserID, "Ann"); !errors.Is(err, facade.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest, got %v", err)
	}
}

// failingTx injects failures into specific transaction operations.
type failingTx struct {
	dal.ReadwriteTransaction
	failGetMulti, failGet, failQuery, failUpdate bool
	failInsertN                                  int // 1-based index of the Insert call to fail
	inserts                                      *int
}

var errInjected = errors.New("injected")

func (f failingTx) GetMulti(ctx context.Context, records []record.Record) error {
	if f.failGetMulti {
		return errInjected
	}
	return f.ReadwriteTransaction.GetMulti(ctx, records)
}

func (f failingTx) Get(ctx context.Context, r record.Record) error {
	if f.failGet {
		return errInjected
	}
	return f.ReadwriteTransaction.Get(ctx, r)
}

func (f failingTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if f.failQuery {
		return nil, errInjected
	}
	return f.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, query)
}

func (f failingTx) Update(ctx context.Context, key *record.Key, updates []update.Update, preconditions ...dal.Precondition) error {
	if f.failUpdate {
		return errInjected
	}
	return f.ReadwriteTransaction.Update(ctx, key, updates, preconditions...)
}

func (f failingTx) Insert(ctx context.Context, r record.Record, options ...dal.InsertOption) error {
	*f.inserts++
	if *f.inserts == f.failInsertN {
		return errInjected
	}
	return f.ReadwriteTransaction.Insert(ctx, r, options...)
}

func runEnsureTx(t *testing.T, db dal.DB, f failingTx) error {
	t.Helper()
	f.inserts = new(int)
	return db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		f.ReadwriteTransaction = tx
		_, err := ensureNonMemberUserContactTx(ctx, f, testSpaceID, guestUserID, "Ann", time.Now())
		return err
	})
}

func TestEnsureNonMemberUserContactTx_Failures(t *testing.T) {
	for name, tc := range map[string]struct {
		withModule bool
		existing   bool
		tx         failingTx
	}{
		"get multi":        {tx: failingTx{failGetMulti: true}},
		"query":            {tx: failingTx{failQuery: true}},
		"get existing":     {existing: true, tx: failingTx{failGet: true}},
		"update module":    {withModule: true, tx: failingTx{failUpdate: true}},
		"insert module":    {tx: failingTx{failInsertN: 1}},
		"insert contact":   {tx: failingTx{failInsertN: 2}},
		"insert authority": {tx: failingTx{failInsertN: 3}},
	} {
		t.Run(name, func(t *testing.T) {
			_, db := newTestDBWithSpace(t)
			if tc.withModule {
				seedActiveContact(t, db, "other")
			}
			if tc.existing {
				seedUserContact(t, db, "a", guestUserID, dbmodels.StatusActive)
			}
			if err := runEnsureTx(t, db, tc.tx); !errors.Is(err, errInjected) {
				t.Fatalf("expected injected error, got %v", err)
			}
		})
	}
}

func TestEnsureNonMemberUserContactTx_SeamFailures(t *testing.T) {
	t.Run("generate ID", func(t *testing.T) {
		orig := generateNonMemberContactID
		t.Cleanup(func() { generateNonMemberContactID = orig })
		generateNonMemberContactID = func(*person.NameFields, []string) (string, error) { return "", errInjected }
		_, db := newTestDBWithSpace(t)
		if err := runEnsureTx(t, db, failingTx{}); !errors.Is(err, errInjected) {
			t.Fatalf("expected injected error, got %v", err)
		}
	})
	t.Run("validate", func(t *testing.T) {
		orig := validateNonMemberContact
		t.Cleanup(func() { validateNonMemberContact = orig })
		validateNonMemberContact = func(*dbo4contactus.ContactDbo) error { return errInjected }
		_, db := newTestDBWithSpace(t)
		if err := runEnsureTx(t, db, failingTx{}); !errors.Is(err, errInjected) {
			t.Fatalf("expected injected error, got %v", err)
		}
	})
}
