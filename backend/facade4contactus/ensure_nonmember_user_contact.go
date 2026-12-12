package facade4contactus

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

// MaxNonMemberContactTitleLength bounds the title (in runes) of a contact
// created by EnsureNonMemberUserContact.
const MaxNonMemberContactTitleLength = 100

// defaultNonMemberContactTitle is used when the caller supplies no title.
const defaultNonMemberContactTitle = "Guest"

// ErrNonMemberUserContactConflict is returned when the Space's stored contacts
// for a user are not a single consistent identity (duplicate briefs, a brief
// whose document disagrees, or a contact document without a brief).
var ErrNonMemberUserContactConflict = errors.New("inconsistent contact identity for user in space")

// Test seams for failures that valid inputs cannot produce.
var (
	generateNonMemberContactID = person.GenerateIDFromNameOrRandom
	validateNonMemberContact   = func(v *dbo4contactus.ContactDbo) error { return v.Validate() }
)

// EnsureNonMemberUserContact returns the ID of the one contact that represents
// userID in the space, creating a non-member person contact when none exists.
//
// It is an internal facade (not an HTTP endpoint) for extensions that let a
// user participate in a Space-owned item without joining the Space, e.g. an
// invited show guest. The created contact carries doc.UserID == userID, status
// active and NO Space-member roles; its brief (with the same UserID) is added
// to the contactus module by a field-path update that leaves other briefs
// untouched. It never adds the user to Space.UserIDs or to the user's
// SpaceIDs, and never creates membership.
//
// An existing contact (member or not) is returned unchanged when exactly one
// module brief carries userID and its active document agrees; any other
// stored shape is ErrNonMemberUserContactConflict. Authorization of the
// caller is the calling extension's responsibility.
func EnsureNonMemberUserContact(ctx context.Context, spaceID coretypes.SpaceID, userID, title string) (contactID string, err error) {
	if title, err = validateNonMemberContactInput(spaceID, userID, title); err != nil {
		return "", err
	}
	var db dal.DB
	if db, err = facade.GetSneatDB(ctx); err != nil {
		return "", err
	}
	err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) (err error) {
		contactID, err = ensureNonMemberUserContactTx(ctx, tx, spaceID, userID, title, time.Now())
		return err
	})
	if err != nil {
		return "", err
	}
	return contactID, nil
}

func validateNonMemberContactInput(spaceID coretypes.SpaceID, userID, title string) (string, error) {
	if err := coretypes.ValidateSpaceID(spaceID); err != nil {
		return "", fmt.Errorf("%w: invalid spaceID: %w", facade.ErrBadRequest, err)
	}
	if userID == "" || !core.IsAlphanumericOrUnderscore(userID) {
		return "", fmt.Errorf("%w: userID must be a non-empty alphanumeric string", facade.ErrBadRequest)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = defaultNonMemberContactTitle
	}
	if utf8.RuneCountInString(title) > MaxNonMemberContactTitleLength {
		return "", fmt.Errorf("%w: title is longer than %d characters", facade.ErrBadRequest, MaxNonMemberContactTitleLength)
	}
	return title, nil
}

func ensureNonMemberUserContactTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	spaceID coretypes.SpaceID,
	userID, title string,
	now time.Time,
) (string, error) {
	// Every read happens before any write (Firestore transaction rule).
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	if err := tx.GetMulti(ctx, []record.Record{space.Record, module.Record}); err != nil {
		return "", fmt.Errorf("failed to load space records: %w", err)
	}
	if !space.Record.Exists() {
		return "", fmt.Errorf("%w: space does not exist", facade.ErrBadRequest)
	}
	var briefID string
	for id, brief := range module.Data.Contacts {
		if brief != nil && brief.UserID == userID {
			if briefID != "" {
				return "", fmt.Errorf("%w: more than one contact brief", ErrNonMemberUserContactConflict)
			}
			briefID = id
		}
	}
	docIDs, err := contactIDsByUserID(ctx, tx, spaceID, userID)
	if err != nil {
		return "", err
	}
	if briefID != "" {
		return briefID, verifyExistingUserContact(ctx, tx, spaceID, briefID, userID, docIDs)
	}
	if len(docIDs) != 0 {
		return "", fmt.Errorf("%w: contact document without a module brief", ErrNonMemberUserContactConflict)
	}
	return createNonMemberUserContact(ctx, tx, space, module, userID, title, now)
}

// contactIDsByUserID returns the IDs of the space's contact documents whose
// userID field equals userID (at most 2, enough to detect duplicates).
func contactIDsByUserID(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, userID string) ([]string, error) {
	parent := dbo4spaceus.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID)
	query := dal.From(dal.NewCollectionRef(const4contactus.ContactsCollection, "c", parent)).
		NewQuery().
		WhereField("userID", dal.Equal, userID).
		Limit(2).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, parent), new(dbo4contactus.ContactDbo))
		})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to query contacts by userID: %w", err)
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, fmt.Sprint(row.Key().ID))
	}
	return ids, nil
}

// activeContactIDsByUserID returns the IDs of the space's active contact
// documents whose userID field equals userID. It filters on status in memory,
// over the same single-field userID query as contactIDsByUserID, so it needs
// no new index.
func activeContactIDsByUserID(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, userID string) ([]string, error) {
	parent := dbo4spaceus.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID)
	query := dal.From(dal.NewCollectionRef(const4contactus.ContactsCollection, "c", parent)).
		NewQuery().
		WhereField("userID", dal.Equal, userID).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, parent), new(dbo4contactus.ContactDbo))
		})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return nil, fmt.Errorf("failed to query contacts by userID: %w", err)
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if contact, _ := row.Data().(*dbo4contactus.ContactDbo); contact != nil && contact.Status == dbmodels.StatusActive {
			ids = append(ids, fmt.Sprint(row.Key().ID))
		}
	}
	return ids, nil
}

func verifyExistingUserContact(ctx context.Context, tx dal.ReadSession, spaceID coretypes.SpaceID, contactID, userID string, docIDs []string) error {
	if len(docIDs) != 1 || docIDs[0] != contactID {
		return fmt.Errorf("%w: contact documents by userID do not match the module brief", ErrNonMemberUserContactConflict)
	}
	contact := dal4contactus.NewContactEntry(spaceID, contactID)
	if err := tx.Get(ctx, contact.Record); err != nil {
		return fmt.Errorf("failed to get contact %s: %w", contactID, err)
	}
	if contact.Data.UserID != userID || contact.Data.Status != dbmodels.StatusActive {
		return fmt.Errorf("%w: contact document is not an active record of the user", ErrNonMemberUserContactConflict)
	}
	return nil
}

func createNonMemberUserContact(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	space dbo4spaceus.SpaceEntry,
	module dal4contactus.ContactusSpaceEntry,
	userID, title string,
	now time.Time,
) (string, error) {
	contactDbo := new(dbo4contactus.ContactDbo)
	contactDbo.CreatedAt = now
	contactDbo.CreatedBy = userID
	contactDbo.Status = dbmodels.StatusActive
	contactDbo.Type = briefs4contactus.ContactTypePerson
	contactDbo.UserID = userID
	contactDbo.Gender = dbmodels.GenderUnknown
	contactDbo.AgeGroup = dbmodels.AgeGroupUnknown
	contactDbo.Names = &person.NameFields{FullName: title}
	contactDbo.Title = title
	contactDbo.ShortTitle = contactDbo.DetermineShortTitle(title, module.Data.Contacts)
	contactDbo.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	if space.Data.Type == coretypes.SpaceTypeFamily {
		contactDbo.CountryID = space.Data.CountryID
	}
	contactID, err := generateNonMemberContactID(contactDbo.Names, module.Data.ContactIDs())
	if err != nil {
		return "", fmt.Errorf("failed to generate contact ID: %w", err)
	}
	contactDbo.RotateAuthorityGenerations()
	contact := dal4contactus.NewContactEntryWithData(space.ID, contactID, contactDbo)
	if err = validateNonMemberContact(contact.Data); err != nil {
		return "", fmt.Errorf("contact record is not valid: %w", err)
	}

	// Field-path update scoped to contacts.<contactID>: never rewrite the whole
	// map (see CreateContactTx for why).
	addContactUpdate := module.Data.AddContact(contactID, &contactDbo.ContactBrief)
	if module.Record.Exists() {
		err = tx.Update(ctx, module.Key, []update.Update{addContactUpdate})
	} else {
		err = tx.Insert(ctx, module.Record)
	}
	if err != nil {
		return "", fmt.Errorf("failed to add contact brief to space module: %w", err)
	}
	if err = tx.Insert(ctx, contact.Record); err != nil {
		return "", fmt.Errorf("failed to insert contact record: %w", err)
	}
	if err = dal4contactus.InsertContactAuthorityEvent(ctx, tx, space.ID, contactID, contact.Data.ContactBase, now, contract4contactus.ContactAuthorityTransitionCreation); err != nil {
		return "", err
	}
	return contactID, nil
}
