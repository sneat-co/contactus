package facade4contactus

import (
	"context"
	"errors"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
)

func TestListSpaceMemberSuggestionsReadsOnlyTheDirectory(t *testing.T) {
	fixture := newActiveMemberFixture()
	space := fixture.space
	space.Data.UserIDs = append(space.Data.UserIDs, "duplicateUser", "invalid/user")
	contacts := fixture.directory.Contacts
	contacts["adult"].Names = &person.NameFields{FirstName: "Zoe", LastName: "Sample", UserName: "privateAccountName"}
	contacts["adult"].Title = "Old name"
	contacts["adult"].DoB = "1980-05-01"
	contacts["child"].Title = "alex"
	contacts["alsoAlex"] = memberPickerBrief("Alex", "")
	contacts["nameFallback"] = memberPickerBrief("", "")
	contacts["nameFallback"].Names = &person.NameFields{UserName: "otherPrivateAccountName"}
	contacts["company"] = memberPickerBrief("Company", "")
	contacts["company"].Type = briefs4contactus.ContactTypeCompany
	contacts["nonmember"] = memberPickerBrief("Nonmember", "")
	contacts["nonmember"].Roles = nil
	contacts["excluded"] = memberPickerBrief("Excluded", "")
	contacts["excluded"].Roles = append(contacts["excluded"].Roles, const4contactus.SpaceMemberRoleExcluded)
	contacts["former"] = memberPickerBrief("Former", "")
	contacts["former"].Roles = append(contacts["former"].Roles, const4contactus.SpaceMemberRoleExMember)
	contacts["stale"] = memberPickerBrief("Stale", "formerUser")
	contacts["duplicate1"] = memberPickerBrief("Duplicate", "duplicateUser")
	contacts["duplicate2"] = memberPickerBrief("Duplicate", "duplicateUser")
	contacts["bad/id"] = memberPickerBrief("Bad contact ID", "")
	contacts["badUserID"] = memberPickerBrief("Bad user ID", "invalid/user")
	contacts["nil"] = nil

	got, err := ListSpaceMemberSuggestions(t.Context(), fixture.tx, space)
	require.NoError(t, err)
	require.Equal(t, []dto4contactus.ActiveSpaceMemberContact{
		{ContactID: "alsoAlex", DisplayName: "Alex"},
		{ContactID: "child", DisplayName: "alex"},
		{ContactID: "nameFallback", DisplayName: "Contact"},
		{ContactID: "adult", DisplayName: "Zoe Sample"},
	}, got)
	require.Equal(t, []string{dal4contactus.NewContactusSpaceKey(space.ID).String()}, fixture.tx.gets)
	require.Empty(t, fixture.tx.batches)
}

func TestListSpaceMemberSuggestionsRejectsInvalidSnapshot(t *testing.T) {
	fixture := newActiveMemberFixture()
	space := fixture.space
	for _, mode := range []string{"nil transaction", "empty", "wrong key", "missing", "storage error", "inactive", "malformed ID"} {
		t.Run(mode, func(t *testing.T) {
			space := space
			var tx dal.ReadTransaction = fixture.tx
			switch mode {
			case "nil transaction":
				tx = nil
			case "empty":
				space = dbo4spaceus.SpaceEntry{}
			case "wrong key":
				space.ID = "otherSpace"
			case "missing":
				space.Record = dbo4spaceus.NewSpaceEntry(space.ID).Record
				space.Record.SetError(record.ErrRecordNotFound)
			case "storage error":
				space.Record = dbo4spaceus.NewSpaceEntry(space.ID).Record
				space.Record.SetError(errors.New("synthetic read failure"))
			case "inactive":
				space = dbo4spaceus.NewSpaceEntry(space.ID)
				space.Data.Status = dbmodels.StatusArchived
			case "malformed ID":
				space.ID = "foreign/space"
			}
			got, err := ListSpaceMemberSuggestions(t.Context(), tx, space)
			require.ErrorIs(t, err, facade.ErrForbidden)
			require.Nil(t, got)
			require.Empty(t, fixture.tx.gets)
			require.Empty(t, fixture.tx.batches)
		})
	}
}

func TestListSpaceMemberSuggestionsMissingDirectoryAndReadFailure(t *testing.T) {
	for _, mode := range []string{"missing record", "not found error", "storage error", "decode error"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newActiveMemberFixture()
			var wantErr error
			switch mode {
			case "missing record":
				delete(fixture.tx.records, dal4contactus.NewContactusSpaceKey(fixture.space.ID).String())
			case "not found error":
				fixture.tx.getErr = record.ErrRecordNotFound
			case "storage error":
				wantErr = errors.New("synthetic directory read failure")
				fixture.tx.getErr = wantErr
			case "decode error":
				wantErr = errors.New("synthetic directory decode failure")
				fixture.tx.recordErrors = map[string]error{dal4contactus.NewContactusSpaceKey(fixture.space.ID).String(): wantErr}
			}
			got, err := ListSpaceMemberSuggestions(t.Context(), fixture.tx, fixture.space)
			if wantErr != nil {
				require.ErrorIs(t, err, wantErr)
				require.Nil(t, got)
			} else {
				require.NoError(t, err)
				require.NotNil(t, got)
				require.Empty(t, got)
			}
			require.Len(t, fixture.tx.gets, 1)
			require.Empty(t, fixture.tx.batches)
		})
	}
}

func TestReviewSpaceMemberSuggestionsOmitsStaleSelections(t *testing.T) {
	fixture := newActiveMemberFixture()
	space := fixture.space
	directoryKey := dal4contactus.NewContactusSpaceKey(space.ID).String()
	fixture.user.MergedIntoUserID = "survivingUser"
	fixture.child.Status = dbmodels.StatusDeleted
	fixture.child.ParentID = "deletedAncestor"
	fixture.directory.Contacts["child"].ParentID = fixture.child.ParentID

	space.Data.UserIDs = append(space.Data.UserIDs, "survivingUser")
	fixture.directory.Contacts["survivor"] = memberPickerBrief("Survivor", "survivingUser")
	fixture.directory.Contacts["retained"] = memberPickerBrief("Retained", "")
	retained := &dbo4contactus.ContactDbo{ContactBase: briefs4contactus.ContactBase{
		ContactBrief: *fixture.directory.Contacts["retained"],
		Status:       dbmodels.StatusActive,
	}}
	fixture.tx.records[dal4contactus.NewContactKey(space.ID, "retained").String()] = retained

	// A stale brief can remain visible during initial display. The source
	// account and contact are first read when their IDs are selected.
	initial, err := ListSpaceMemberSuggestions(t.Context(), fixture.tx, space)
	require.NoError(t, err)
	require.Equal(t, []dto4contactus.ActiveSpaceMemberContact{
		{ContactID: "child", DisplayName: "Alex"},
		{ContactID: "retained", DisplayName: "Retained"},
		{ContactID: "survivor", DisplayName: "Survivor"},
		{ContactID: "adult", DisplayName: "Zoe"},
	}, initial)
	require.Equal(t, []string{directoryKey}, fixture.tx.gets)
	require.Empty(t, fixture.tx.batches)

	got, unavailable, err := ReviewSpaceMemberSuggestions(t.Context(), fixture.tx, space, []string{"adult", "retained", "child", "missing"})
	require.NoError(t, err)
	require.Equal(t, []string{"adult", "child", "missing"}, unavailable)
	require.Equal(t, []dto4contactus.ActiveSpaceMemberContact{
		{ContactID: "retained", DisplayName: "Retained"},
		{ContactID: "survivor", DisplayName: "Survivor"},
	}, got)
	require.Equal(t, []string{directoryKey, directoryKey}, fixture.tx.gets)
	require.Equal(t, [][]string{{
		dal4contactus.NewContactKey(space.ID, "adult").String(),
		dbo4userus.NewUserKey("adultUser").String(),
		dal4contactus.NewContactKey(space.ID, "retained").String(),
		dal4contactus.NewContactKey(space.ID, "child").String(),
	}}, fixture.tx.batches)
	require.Contains(t, fixture.directory.Contacts, "adult")
	require.Contains(t, fixture.directory.Contacts, "child")
}

func TestReviewSpaceMemberSuggestionsReadFailuresAndInvalidIDs(t *testing.T) {
	fixture := newActiveMemberFixture()
	space := fixture.space
	for _, selection := range [][]string{{"adult", "adult"}, {"bad/id"}} {
		got, unavailable, err := ReviewSpaceMemberSuggestions(t.Context(), fixture.tx, space, selection)
		require.ErrorIs(t, err, facade.ErrBadRequest)
		require.Nil(t, got)
		require.Nil(t, unavailable)
	}
	require.Empty(t, fixture.tx.gets)
	require.Empty(t, fixture.tx.batches)

	got, unavailable, err := ReviewSpaceMemberSuggestions(t.Context(), fixture.tx, space, nil)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Empty(t, unavailable)
	require.Len(t, fixture.tx.gets, 1)
	require.Empty(t, fixture.tx.batches)

	failure := errors.New("synthetic read failure")
	fixture.tx.getErr = failure
	got, unavailable, err = ReviewSpaceMemberSuggestions(t.Context(), fixture.tx, space, []string{"adult"})
	require.ErrorIs(t, err, failure)
	require.Nil(t, got)
	require.Nil(t, unavailable)

	fixture.tx.getErr = nil
	fixture.tx.multiErr = failure
	got, unavailable, err = ReviewSpaceMemberSuggestions(t.Context(), fixture.tx, space, []string{"adult"})
	require.ErrorIs(t, err, failure)
	require.Nil(t, got)
	require.Nil(t, unavailable)

	fixture.tx.multiErr = record.ErrRecordNotFound
	got, unavailable, err = ReviewSpaceMemberSuggestions(t.Context(), fixture.tx, space, []string{"adult"})
	require.NoError(t, err)
	require.Equal(t, []dto4contactus.ActiveSpaceMemberContact{{ContactID: "child", DisplayName: "Alex"}}, got)
	require.Equal(t, []string{"adult"}, unavailable)
}

func TestValidateActiveSpaceMemberContactsReadsOnlySelectedKeys(t *testing.T) {
	for _, selection := range [][]string{{"adult", "child"}, {"child"}} {
		fixture := newActiveMemberFixture()
		space := fixture.space
		// Legacy membership briefs may lack a mirrored status.
		fixture.user.Spaces[string(space.ID)].Status = ""
		require.NoError(t, ValidateActiveSpaceMemberContacts(t.Context(), fixture.tx, space, selection))
		require.Equal(t, []string{dal4contactus.NewContactusSpaceKey(space.ID).String()}, fixture.tx.gets)
		want := []string{dal4contactus.NewContactKey(space.ID, "child").String()}
		if len(selection) == 2 {
			want = append([]string{dal4contactus.NewContactKey(space.ID, "adult").String(), dbo4userus.NewUserKey("adultUser").String()}, want...)
		}
		require.Equal(t, [][]string{want}, fixture.tx.batches)
	}
}

func TestValidateActiveSpaceMemberContactsRejectsInvalidSelections(t *testing.T) {
	fixture := newActiveMemberFixture()
	require.NoError(t, ValidateActiveSpaceMemberContacts(t.Context(), fixture.tx, fixture.space, nil))
	for _, ids := range [][]string{{""}, {"differentSpace:child"}, {"bad/id"}, {"adult", "adult"}} {
		require.ErrorIs(t, ValidateActiveSpaceMemberContacts(t.Context(), fixture.tx, fixture.space, ids), facade.ErrBadRequest)
	}
	require.Empty(t, fixture.tx.gets)
	require.Empty(t, fixture.tx.batches)

	failure := errors.New("synthetic directory read failure")
	fixture.tx.getErr = failure
	require.ErrorIs(t, ValidateActiveSpaceMemberContacts(t.Context(), fixture.tx, fixture.space, []string{"adult"}), failure)
	fixture.tx.getErr = nil

	fixture.directory.Contacts["stale"] = memberPickerBrief("Former user with a stale brief", "formerUser")
	fixture.tx.records[dal4contactus.NewContactKey("differentSpace", "foreign").String()] = fixture.adult
	for _, id := range []string{"stale", "foreign", "unknown"} {
		require.ErrorIs(t, ValidateActiveSpaceMemberContacts(t.Context(), fixture.tx, fixture.space, []string{id}), facade.ErrBadRequest)
	}
	require.Empty(t, fixture.tx.batches)
}

func TestValidateActiveSpaceMemberContactsRejectsChangedContactOrAccount(t *testing.T) {
	for _, mode := range []string{"missing contact", "archived contact", "deleted contact", "contact changed type", "contact ended",
		"contact lost membership", "contact changed roles", "binding changed", "child gained binding", "missing account", "archived account",
		"merged account", "missing index", "missing brief", "brief points elsewhere", "archived brief", "brief lost membership", "brief excluded",
		"brief ex-member", "not found error", "storage error", "decode error"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newActiveMemberFixture()
			space := fixture.space
			v := fixture.user.Spaces[string(space.ID)]
			contactID := "adult"
			wantErr := facade.ErrBadRequest
			switch mode {
			case "missing contact":
				delete(fixture.tx.records, dal4contactus.NewContactKey(space.ID, contactID).String())
			case "archived contact":
				fixture.adult.Status = dbmodels.StatusArchived
			case "deleted contact":
				fixture.adult.Status = dbmodels.StatusDeleted
			case "contact changed type":
				fixture.adult.Type = briefs4contactus.ContactTypeCompany
			case "contact ended":
				fixture.adult.Roles = append(fixture.adult.Roles, const4contactus.SpaceMemberRoleExMember)
			case "contact lost membership":
				fixture.adult.Roles = nil
			case "contact changed roles":
				fixture.adult.Roles = append(fixture.adult.Roles, const4contactus.SpaceMemberRoleAdmin)
			case "binding changed":
				fixture.adult.UserID = "anotherUser"
			case "child gained binding":
				contactID = "child"
				fixture.child.UserID = "anotherUser"
			case "missing account":
				delete(fixture.tx.records, dbo4userus.NewUserKey("adultUser").String())
			case "archived account":
				fixture.user.Status = dbmodels.StatusArchived
			case "merged account":
				fixture.user.MergedIntoUserID = "anotherUser"
			case "missing index":
				fixture.user.SpaceIDs = nil
			case "missing brief":
				fixture.user.Spaces = nil
			case "brief points elsewhere":
				v.UserContactID = "anotherContact"
			case "archived brief":
				v.Status = dbmodels.StatusArchived
			case "brief lost membership":
				v.Roles = nil
			case "brief excluded":
				v.Roles = append(v.Roles, const4contactus.SpaceMemberRoleExcluded)
			case "brief ex-member":
				v.Roles = append(v.Roles, const4contactus.SpaceMemberRoleExMember)
			case "not found error":
				fixture.tx.multiErr = record.ErrRecordNotFound
			case "storage error":
				wantErr = errors.New("synthetic batch read failure")
				fixture.tx.multiErr = wantErr
			case "decode error":
				wantErr = errors.New("synthetic contact decode failure")
				fixture.tx.recordErrors = map[string]error{dal4contactus.NewContactKey(space.ID, contactID).String(): wantErr}
			}
			require.ErrorIs(t, ValidateActiveSpaceMemberContacts(t.Context(), fixture.tx, space, []string{contactID}), wantErr)
			require.Equal(t, []string{dal4contactus.NewContactusSpaceKey(space.ID).String()}, fixture.tx.gets)
			require.Len(t, fixture.tx.batches, 1)
		})
	}
}

type activeMemberFixture struct {
	space        dbo4spaceus.SpaceEntry
	directory    *dbo4contactus.ContactusSpaceDbo
	adult, child *dbo4contactus.ContactDbo
	user         *dbo4userus.UserDbo
	tx           *activeMemberReadTx
}

func newActiveMemberFixture() activeMemberFixture {
	space := dbo4spaceus.NewSpaceEntry("familySpace")
	space.Data.Status = dbmodels.StatusActive
	space.Data.UserIDs = []string{"adultUser"}
	adultBrief := memberPickerBrief("Zoe", "adultUser")
	childBrief := memberPickerBrief("Alex", "")
	childBrief.Roles = append(childBrief.Roles, const4contactus.SpaceMemberRoleChild)
	directory := new(dbo4contactus.ContactusSpaceDbo)
	directory.Contacts = map[string]*briefs4contactus.ContactBrief{"adult": adultBrief, "child": childBrief}
	adult := new(dbo4contactus.ContactDbo)
	adult.ContactBrief = *adultBrief
	adult.Status = dbmodels.StatusActive
	child := new(dbo4contactus.ContactDbo)
	child.ContactBrief = *childBrief
	child.Status = dbmodels.StatusActive
	user := new(dbo4userus.UserDbo)
	user.Status = dbmodels.StatusActive
	user.SetSpaceBrief(space.ID, &dbo4userus.UserSpaceBrief{
		SpaceBrief:    space.Data.SpaceBrief,
		UserContactID: "adult",
		Roles:         []string{const4contactus.SpaceMemberRoleMember},
	})
	tx := &activeMemberReadTx{records: map[string]any{
		dal4contactus.NewContactusSpaceKey(space.ID).String():   directory,
		dal4contactus.NewContactKey(space.ID, "adult").String(): adult,
		dal4contactus.NewContactKey(space.ID, "child").String(): child,
		dbo4userus.NewUserKey("adultUser").String():             user,
	}}
	return activeMemberFixture{space: space, directory: directory, adult: adult, child: child, user: user, tx: tx}
}

func memberPickerBrief(title, userID string) *briefs4contactus.ContactBrief {
	brief := &briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Title: title}
	brief.UserID = userID
	brief.Roles = []string{const4contactus.SpaceMemberRoleMember}
	return brief
}

// Embedding an uninitialized transaction makes any operation besides the
// instrumented keyed reads fail the test, including all forms of queries.
type activeMemberReadTx struct {
	dal.ReadTransaction
	records          map[string]any
	recordErrors     map[string]error
	getErr, multiErr error
	gets             []string
	batches          [][]string
}

func (tx *activeMemberReadTx) Get(_ context.Context, rec record.Record) error {
	tx.gets = append(tx.gets, rec.Key().String())
	if tx.getErr != nil {
		return tx.getErr
	}
	tx.load(rec)
	return nil
}

func (tx *activeMemberReadTx) GetMulti(_ context.Context, records []record.Record) error {
	keys := make([]string, len(records))
	for i, rec := range records {
		keys[i] = rec.Key().String()
	}
	tx.batches = append(tx.batches, keys)
	if tx.multiErr != nil {
		return tx.multiErr
	}
	for _, rec := range records {
		tx.load(rec)
	}
	return nil
}

func (tx *activeMemberReadTx) load(rec record.Record) {
	key := rec.Key().String()
	if err := tx.recordErrors[key]; err != nil {
		rec.SetError(err)
		return
	}
	value, ok := tx.records[key]
	if !ok {
		rec.SetError(record.ErrRecordNotFound)
		return
	}
	switch dst := rec.Data().(type) {
	case *dbo4contactus.ContactusSpaceDbo:
		*dst = *value.(*dbo4contactus.ContactusSpaceDbo)
	case *dbo4contactus.ContactDbo:
		*dst = *value.(*dbo4contactus.ContactDbo)
	case *dbo4userus.UserDbo:
		*dst = *value.(*dbo4userus.UserDbo)
	default:
		panic("unexpected read projection")
	}
}
