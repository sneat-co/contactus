package facade4contactus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func profileRequest(contactID string) dto4contactus.ContactProfileRequest {
	return dto4contactus.ContactProfileRequest{ContactRequest: dto4contactus.ContactRequest{
		SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID},
		ContactID:    contactID,
	}}
}

func putProfileRecord(t *testing.T, db dal.DB, rec record.Record) {
	t.Helper()
	require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return dal.WithoutValidation(tx).Set(ctx, rec)
	}))
}

func profilePtr[T any](value T) *T { return &value }

func TestContactProfileKeepsRevisionAndRejectsStaleEdits(t *testing.T) {
	_, db := newRoleGateFixture(t)
	tracked := &profileTrackingDB{DB: db}
	ctx := facade.NewContextWithUserID(facade.WithSneatDB(t.Context(), tracked), roleGateMemberUserID)
	request := profileRequest(roleGateOtherContactID)
	contact := readRoleGateContact(t, db, request.ContactID)
	contact.Data.Names = &person.NameFields{
		FirstName: "Other", NickName: "O", MiddleName: "M",
	}
	contact.Data.Roles = append(contact.Data.Roles, const4contactus.SpaceMemberRoleChild)
	putProfileRecord(t, db, contact.Record)
	directory := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(ctx, directory.Record))
	// The same roles in a different order still describe the same contact.
	directory.Data.Contacts[contact.ID].Roles = []string{
		const4contactus.SpaceMemberRoleChild, const4contactus.SpaceMemberRoleMember,
	}
	putProfileRecord(t, db, directory.Record)

	seen, err := GetContactProfile(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "Other (O)", seen.Title)
	require.True(t, seen.HasOtherName)
	require.Equal(t, "Contact", seen.FallbackTitle)
	require.Equal(t, "O", seen.Nickname)
	require.True(t, seen.IsChild)
	require.Equal(t, []string{
		dbo4spaceus.NewSpaceEntry(testSpaceID).Key.String(),
		directory.Key.String(),
		contact.Key.String(),
	}, tracked.reads)

	edited, err := SaveContactProfile(ctx, dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      &seen.Revision,
		Changes: dto4contactus.ContactNameChanges{
			FirstName: profilePtr("  Ada  "),
			LastName:  profilePtr(" Lovelace "),
			Nickname:  profilePtr(""),
		},
	})
	require.NoError(t, err)
	require.Equal(t, "Ada Lovelace", edited.Title)
	require.Equal(t, "", edited.Nickname)
	require.Equal(t, seen.Revision+1, edited.Revision)
	require.True(t, edited.IsChild)

	_, err = SaveContactProfile(ctx, dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      &seen.Revision,
		Changes:               dto4contactus.ContactNameChanges{FirstName: profilePtr("Stale draft")},
	})
	require.ErrorIs(t, err, facade.ErrConflict)
	actual := readRoleGateContact(t, db, request.ContactID)
	require.Equal(t, "Ada", actual.Data.Names.FirstName)
	require.Equal(t, "M", actual.Data.Names.MiddleName)
	require.Equal(t, edited.Revision, actual.Data.Version)
	require.Contains(t, actual.Data.Roles, const4contactus.SpaceMemberRoleChild)

	retried, err := SaveContactProfile(ctx, dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      &edited.Revision,
		Changes:               dto4contactus.ContactNameChanges{Nickname: profilePtr("Countess")},
	})
	require.NoError(t, err)
	require.Equal(t, edited.Revision+1, retried.Revision)
	require.Equal(t, "Ada (Countess) Lovelace", retried.Title)
}

func TestContactProfilePreservesAStoredFullName(t *testing.T) {
	base, db := newRoleGateFixture(t)
	ctx := facade.NewContextWithUserID(base, roleGateMemberUserID)
	request := profileRequest(roleGateOtherContactID)
	contact := readRoleGateContact(t, db, request.ContactID)
	contact.Data.Names = &person.NameFields{FullName: "Ada Lovelace"}
	putProfileRecord(t, db, contact.Record)

	seen, err := GetContactProfile(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "Ada Lovelace", seen.FullName)
	require.Empty(t, seen.FirstName)
	saved, err := SaveContactProfile(ctx, dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      &seen.Revision,
		Changes:               dto4contactus.ContactNameChanges{FirstName: profilePtr("Ada")},
	})
	require.NoError(t, err)
	require.Equal(t, "Ada Lovelace", saved.Title)
	require.Equal(t, "Ada Lovelace", saved.FullName)
	require.Equal(t, "Ada", saved.FirstName)

	actual := readRoleGateContact(t, db, request.ContactID)
	require.Equal(t, "Ada Lovelace", actual.Data.Names.FullName)
	directory := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(ctx, directory.Record))
	require.Equal(t, "Ada Lovelace", directory.Data.Contacts[contact.ID].Names.FullName)
}

func TestWebProfileReviewsFullAndMiddleNameWithoutChangingChatFields(t *testing.T) {
	base, db := newRoleGateFixture(t)
	ctx := facade.NewContextWithUserID(base, roleGateMemberUserID)
	request := profileRequest(roleGateOtherContactID)
	contact := readRoleGateContact(t, db, request.ContactID)
	contact.Data.Names = &person.NameFields{
		FirstName: "Ada", MiddleName: "Byron", LastName: "Lovelace", FullName: "Ada Byron Lovelace",
		UserName: "private_handle",
	}
	putProfileRecord(t, db, contact.Record)

	seen, err := GetWebContactProfile(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "Ada Byron Lovelace", seen.Title)
	require.Equal(t, "Byron", seen.MiddleName)
	require.True(t, seen.HasRetainedName)

	edit := dto4contactus.WebContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      &seen.Revision,
		Changes: dto4contactus.WebContactNameChanges{
			MiddleName: profilePtr("Augusta"),
		},
	}
	saved, err := SaveWebContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, seen.Title, saved.Title)
	require.Equal(t, "Augusta", saved.MiddleName)
	edit.ExpectedRevision = &saved.Revision
	edit.Changes = dto4contactus.WebContactNameChanges{FullName: profilePtr("Countess of Lovelace")}
	saved, err = SaveWebContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, "Countess of Lovelace", saved.Title)
	edit.ExpectedRevision = &saved.Revision
	edit.Changes = dto4contactus.WebContactNameChanges{FullName: profilePtr("")}
	saved, err = SaveWebContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, "Ada Augusta Lovelace", saved.Title)
	require.Empty(t, saved.FullName)
	chat, err := GetContactProfile(ctx, request)
	require.NoError(t, err)
	require.Equal(t, "Ada Lovelace", chat.Title)

	edit.ExpectedRevision = &saved.Revision
	edit.Changes = dto4contactus.WebContactNameChanges{
		ContactNameChanges: dto4contactus.ContactNameChanges{FirstName: profilePtr(""), LastName: profilePtr("")},
	}
	saved, err = SaveWebContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, "Augusta", saved.Title)
	actual := readRoleGateContact(t, db, request.ContactID)
	require.Equal(t, &person.NameFields{MiddleName: "Augusta", UserName: "private_handle"}, actual.Data.Names)

	edit.ExpectedRevision = &saved.Revision
	edit.Changes = dto4contactus.WebContactNameChanges{MiddleName: profilePtr("")}
	saved, err = SaveWebContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, "Contact", saved.Title)
	require.Empty(t, saved.MiddleName)
}

func TestWebProfileNameLengthCountsUTF16Units(t *testing.T) {
	base, db := newRoleGateFixture(t)
	ctx := facade.NewContextWithUserID(base, roleGateMemberUserID)
	request := profileRequest(roleGateOtherContactID)
	contact := readRoleGateContact(t, db, request.ContactID)
	contact.Data.Names.LastName = strings.Repeat("x", 51)
	putProfileRecord(t, db, contact.Record)
	seen, err := GetWebContactProfile(ctx, request)
	require.NoError(t, err)
	edit := dto4contactus.WebContactProfileEdit{
		ContactProfileRequest: request, ExpectedRevision: &seen.Revision,
	}
	for _, field := range []struct {
		key   string
		value **string
	}{
		{"firstName", &edit.Changes.FirstName},
		{"middleName", &edit.Changes.MiddleName},
		{"lastName", &edit.Changes.LastName},
		{"nickname", &edit.Changes.Nickname},
		{"fullName", &edit.Changes.FullName},
	} {
		*field.value = profilePtr(strings.Repeat("😀", 26))
		_, err := SaveWebContactProfile(ctx, edit)
		require.ErrorContains(t, err, field.key)
		*field.value = nil
	}

	edit.Changes.MiddleName = profilePtr(strings.Repeat("😀", 25))
	saved, err := SaveWebContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, seen.LastName, saved.LastName)
	require.Equal(t, *edit.Changes.MiddleName, saved.MiddleName)
}

func TestContactSearchReadsOnlyTheCurrentDirectory(t *testing.T) {
	_, db := newRoleGateFixture(t)
	tracked := &profileTrackingDB{DB: db}
	ctx := facade.NewContextWithUserID(facade.WithSneatDB(t.Context(), tracked), roleGateMemberUserID)
	directory := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(ctx, directory.Record))
	directory.Data.Contacts["a_dupe"] = &briefs4contactus.ContactBrief{
		Type: briefs4contactus.ContactTypePerson, Title: "Same",
	}
	directory.Data.Contacts["b_dupe"] = &briefs4contactus.ContactBrief{
		Type: briefs4contactus.ContactTypePerson, ShortTitle: "Same",
		Roles: []string{const4contactus.SpaceMemberRoleChild},
	}
	directory.Data.Contacts["nickname_only"] = &briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Names:    &person.NameFields{UserName: "privatePlatformName"},
		AgeGroup: dbmodels.AgeGroupChild,
	}
	directory.Data.Contacts["hidden"] = &briefs4contactus.ContactBrief{
		Type: briefs4contactus.ContactTypePerson, Title: "Same Hidden",
		Roles: []string{const4contactus.SpaceMemberRoleExcluded},
	}
	directory.Data.Contacts["bad/key"] = directory.Data.Contacts["a_dupe"]
	directory.Data.Contacts["nil"] = nil
	for i := range contactSearchLimit + 1 {
		id := fmt.Sprintf("person_%02d", i)
		directory.Data.Contacts[id] = &briefs4contactus.ContactBrief{
			Type: briefs4contactus.ContactTypePerson, Title: id,
		}
	}
	putProfileRecord(t, db, directory.Record)

	request := dto4contactus.ContactSearchRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, Query: " SAMe "}
	result, err := SearchContacts(ctx, request)
	require.NoError(t, err)
	require.Equal(t, []dto4contactus.ContactSummary{
		{ID: "a_dupe", Title: "Same"},
		{ID: "b_dupe", Title: "Same", IsChild: true},
	}, result.Contacts)
	require.False(t, result.Truncated)
	require.Equal(t, []string{
		dbo4spaceus.NewSpaceEntry(testSpaceID).Key.String(),
		directory.Key.String(),
	}, tracked.reads)

	request.Query = ""
	result, err = SearchContacts(ctx, request)
	require.NoError(t, err)
	require.True(t, result.Truncated)
	require.Len(t, result.Contacts, contactSearchLimit)
	require.Contains(t, result.Contacts, dto4contactus.ContactSummary{
		ID: "nickname_only", Title: "Contact", IsChild: false,
	})
}

func TestContactProfileReadAndWriteRefusals(t *testing.T) {
	base, db := newRoleGateFixture(t)
	ctx := facade.NewContextWithUserID(base, roleGateMemberUserID)
	outsider := facade.NewContextWithUserID(base, "outsider")
	request := profileRequest(roleGateOtherContactID)
	edit := dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      profilePtr(0),
		Changes:               dto4contactus.ContactNameChanges{FirstName: profilePtr("New")},
	}
	_, err := GetContactProfile(ctx, profileRequest("../bad"))
	require.Error(t, err)
	_, err = GetContactProfile(outsider, request)
	require.ErrorIs(t, err, facade.ErrForbidden)
	_, err = GetContactProfile(ctx, profileRequest("missing"))
	require.ErrorIs(t, err, facade.ErrNotFound)
	_, err = SaveContactProfile(outsider, edit)
	require.Error(t, err)
	invalid := edit
	invalid.ExpectedRevision = nil
	_, err = SaveContactProfile(ctx, invalid)
	require.Error(t, err)

	contact := readRoleGateContact(t, db, roleGateOtherContactID)
	contact.Data.Names = nil
	contact.Data.Title = "Display title"
	putProfileRecord(t, db, contact.Record)
	profile, err := GetContactProfile(ctx, request)
	require.NoError(t, err)
	require.Empty(t, profile.FirstName)
	require.Equal(t, "Display title", profile.Title)

	contact.Data.Status = dbmodels.StatusArchived
	putProfileRecord(t, db, contact.Record)
	_, err = GetContactProfile(ctx, request)
	require.ErrorIs(t, err, facade.ErrNotFound)
	_, err = SaveContactProfile(ctx, edit)
	require.ErrorIs(t, err, facade.ErrNotFound)

	// A stale contact brief cannot cause the editor to recreate a projection.
	contact.Data.Status = dbmodels.StatusActive
	putProfileRecord(t, db, contact.Record)
	directory := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(t.Context(), directory.Record))
	brief := directory.Data.Contacts[contact.ID]
	delete(directory.Data.Contacts, contact.ID)
	putProfileRecord(t, db, directory.Record)
	_, err = GetContactProfile(ctx, request)
	require.ErrorIs(t, err, facade.ErrNotFound)
	_, err = SaveContactProfile(ctx, edit)
	require.ErrorIs(t, err, facade.ErrNotFound)

	// The keyed directory can exclude a person while their document is still active.
	for _, roles := range [][]string{
		{const4contactus.SpaceMemberRoleExcluded},
		{const4contactus.SpaceMemberRoleChild},
	} {
		drifted := *brief
		drifted.Roles = roles
		directory.Data.Contacts[contact.ID] = &drifted
		putProfileRecord(t, db, directory.Record)
		_, err = GetContactProfile(ctx, request)
		require.ErrorIs(t, err, facade.ErrNotFound)
		_, err = SaveContactProfile(ctx, edit)
		require.ErrorIs(t, err, facade.ErrNotFound)
	}

	directory.Data.Contacts["projection_only"] = brief
	putProfileRecord(t, db, directory.Record)
	_, err = GetContactProfile(ctx, profileRequest("projection_only"))
	require.ErrorIs(t, err, facade.ErrNotFound)

	// A stored titled person may lack a names projection. Start a name for
	// that record through the normal projection writer.
	brief.Names = nil
	brief.Title = "Display title"
	directory.Data.Contacts[contact.ID] = brief
	putProfileRecord(t, db, directory.Record)
	edit.Changes.FirstName = profilePtr("")
	_, err = SaveContactProfile(ctx, edit)
	require.Error(t, err)
	edit.Changes.FirstName = profilePtr("Added")
	got, err := SaveContactProfile(ctx, edit)
	require.NoError(t, err)
	require.Equal(t, "Added", got.FirstName)

	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(t.Context(), space.Record))
	space.Data.Status = dbmodels.StatusArchived
	putProfileRecord(t, db, space.Record)
	_, err = SaveContactProfile(ctx, edit)
	require.Error(t, err)
}

func TestContactProfileWriteFailures(t *testing.T) {
	base, db := newRoleGateFixture(t)
	request := profileRequest(roleGateOtherContactID)
	edit := dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      profilePtr(0),
		Changes:               dto4contactus.ContactNameChanges{FirstName: profilePtr("New")},
	}
	contact := readRoleGateContact(t, db, request.ContactID)
	badContact := &profileTrackingDB{DB: db, failKey: contact.Key.String()}
	ctx := facade.NewContextWithUserID(facade.WithSneatDB(t.Context(), badContact), roleGateMemberUserID)
	_, err := SaveContactProfile(ctx, edit)
	require.ErrorContains(t, err, "read failed")
	_, err = GetContactProfile(ctx, request)
	require.ErrorContains(t, err, "read failed")

	badWrite := &profileTrackingDB{DB: db, failWrite: true}
	ctx = facade.NewContextWithUserID(facade.WithSneatDB(t.Context(), badWrite), roleGateMemberUserID)
	_, err = SaveContactProfile(ctx, edit)
	require.ErrorContains(t, err, "tx update failed")
	require.Equal(t, contact.Data.Names, readRoleGateContact(t, db, request.ContactID).Data.Names)

	contact.Data.Gender = "unknown-gender-value"
	putProfileRecord(t, db, contact.Record)
	ctx = facade.NewContextWithUserID(base, roleGateMemberUserID)
	_, err = SaveContactProfile(ctx, edit)
	require.ErrorContains(t, err, "contact DBO is not valid")
}

func TestContactProfileEditRepairsLegacyNamePadding(t *testing.T) {
	base, db := newRoleGateFixture(t)
	ctx := facade.NewContextWithUserID(base, roleGateMemberUserID)
	request := profileRequest(roleGateOtherContactID)
	contact := readRoleGateContact(t, db, request.ContactID)
	contact.Data.Names = &person.NameFields{
		FirstName: " Ada ", LastName: "Lovelace ", MiddleName: " Byron ", FullName: " Ada Lovelace ",
		NickName: "A", UserName: "other_handle",
	}
	putProfileRecord(t, db, contact.Record)

	saved, err := SaveContactProfile(ctx, dto4contactus.ContactProfileEdit{
		ContactProfileRequest: request,
		ExpectedRevision:      &contact.Data.Version,
		Changes:               dto4contactus.ContactNameChanges{FirstName: profilePtr("Ada")},
	})
	require.NoError(t, err)
	require.Equal(t, "Ada Lovelace", saved.Title)
	require.Equal(t, contact.Data.Version+1, saved.Revision)
	want := person.NameFields{
		FirstName: "Ada", LastName: "Lovelace", MiddleName: "Byron", FullName: "Ada Lovelace",
		NickName: "A", UserName: "other_handle",
	}
	actual := readRoleGateContact(t, db, request.ContactID)
	require.Equal(t, &want, actual.Data.Names)
	directory := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	require.NoError(t, db.Get(ctx, directory.Record))
	require.Equal(t, &want, directory.Data.Contacts[contact.ID].Names)
}

func TestContactProfileReadFailures(t *testing.T) {
	base, db := newRoleGateFixture(t)
	ctx := facade.NewContextWithUserID(base, roleGateMemberUserID)
	request := dto4contactus.ContactSearchRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}}
	invalid := request
	invalid.SpaceID = ""
	_, err := SearchContacts(ctx, invalid)
	require.Error(t, err)
	_, err = SearchContacts(facade.NewContextWithUserID(base, "outsider"), request)
	require.ErrorIs(t, err, facade.ErrForbidden)

	noDB := facade.NewContextWithUserID(facade.WithSneatDBProvider(t.Context(), func(context.Context) (dal.DB, error) {
		return nil, errors.New("db unavailable")
	}), roleGateMemberUserID)
	_, err = SearchContacts(noDB, request)
	require.ErrorContains(t, err, "db unavailable")

	badDirectory := &profileTrackingDB{DB: db, failKey: dal4contactus.NewContactusSpaceEntry(testSpaceID).Key.String()}
	ctx = facade.NewContextWithUserID(facade.WithSneatDB(t.Context(), badDirectory), roleGateMemberUserID)
	_, err = SearchContacts(ctx, request)
	require.ErrorContains(t, err, "read failed")
	_, err = GetContactProfile(ctx, profileRequest(roleGateOtherContactID))
	require.ErrorContains(t, err, "read failed")

	request.SpaceID = coretypes.SpaceID("missing")
	_, err = SearchContacts(ctx, request)
	require.True(t, record.IsNotFound(err))
}

type profileTrackingDB struct {
	dal.DB
	reads     []string
	failKey   string
	failWrite bool
}

func (db *profileTrackingDB) RunReadonlyTransaction(ctx context.Context, worker dal.ROTxWorker, opts ...dal.TransactionOption) error {
	return db.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return worker(ctx, profileTrackingRead{ReadTransaction: tx, db: db})
	}, opts...)
}

func (db *profileTrackingDB) RunReadwriteTransaction(ctx context.Context, worker dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if db.failWrite {
			tx = mockFailUpdateTx{ReadwriteTransaction: tx}
		}
		return worker(ctx, profileNoQueryWrite{ReadwriteTransaction: tx, failKey: db.failKey})
	}, opts...)
}

type profileTrackingRead struct {
	dal.ReadTransaction
	db *profileTrackingDB
}

func (tx profileTrackingRead) Get(ctx context.Context, rec record.Record) error {
	key := rec.Key().String()
	tx.db.reads = append(tx.db.reads, key)
	if key == tx.db.failKey {
		return errors.New("read failed")
	}
	return tx.ReadTransaction.Get(ctx, rec)
}

func (profileTrackingRead) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	panic("unexpected contact read query")
}

type profileNoQueryWrite struct {
	dal.ReadwriteTransaction
	failKey string
}

func (tx profileNoQueryWrite) GetMulti(ctx context.Context, records []record.Record) error {
	for _, rec := range records {
		if rec.Key().String() == tx.failKey {
			return errors.New("read failed")
		}
	}
	return tx.ReadwriteTransaction.GetMulti(ctx, records)
}

func (profileNoQueryWrite) ExecuteQueryToRecordsReader(context.Context, dal.Query) (dal.RecordsReader, error) {
	panic("unexpected contact edit query")
}
