package facade4contactus

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/auth/accountguard"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

type PrivateGroupContact struct{ ContactID, AccountContinuityID string }

// Preparation is an owning private identity reservation, not membership. It is
// never copied onto a user's global indexes or the public group brief.
type privateGroupContactPreparation struct {
	Version             int               `json:"version" firestore:"version"`
	SpaceID             coretypes.SpaceID `json:"spaceID" firestore:"spaceID"`
	LineageID           string            `json:"lineageID" firestore:"lineageID"`
	UID                 string            `json:"uid" firestore:"uid"`
	ContactID           string            `json:"contactID" firestore:"contactID"`
	AccountContinuityID string            `json:"accountContinuityID" firestore:"accountContinuityID"`
	CreatedAtUTC        time.Time         `json:"createdAtUTC" firestore:"createdAtUTC"`
}

func privateGroupContactIdentity(spaceID coretypes.SpaceID, uid string) (string, *record.Key) {
	hash := sha256.Sum256([]byte(string(spaceID) + "\x00" + uid))
	encoded := hex.EncodeToString(hash[:])
	return "p" + encoded[:32], record.NewKeyWithParentAndID(dal4contactus.NewContactusSpaceKey(spaceID), "privateContactPreparations", encoded)
}
func checkPrivateGroupContactUniqueness(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, uid, contactID string, bound bool) error {
	parent := dal4contactus.NewContactusSpaceKey(spaceID)
	query := dal.From(dal.NewCollectionRef(const4contactus.ContactsCollection, "", parent)).NewQuery().WhereField("userID", dal.Equal, uid).Limit(2).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, parent), new(dbo4contactus.ContactDbo))
	})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return err
	}
	if (!bound && len(rows) != 0) || (bound && (len(rows) != 1 || !rows[0].Key().Equal(dal4contactus.NewContactKey(spaceID, contactID)))) {
		return c.ErrPrivateMembershipAmbiguous
	}
	return nil
}

// EnsurePrivateGroupContact reserves one canonical invitee contact without
// admitting them. Current system ownership of the ORIGINAL group creation
// receipt is reverified; the joining human is not required to be its creator.
// The product still authorizes invitation/eligibility and performs the later
// native admission transaction. No roles, active user binding or personal
// Space brief are created here, and no profile handles are copied.
func EnsurePrivateGroupContact(ctx facade.ContextWithUser, group PrivateGroupIdentity, uid string) (PrivateGroupContact, error) {
	owner, err := privateGroupOwner(ctx)
	if err != nil {
		return PrivateGroupContact{}, err
	}
	if uid == "" || strings.TrimSpace(uid) != uid || strings.ContainsAny(uid, "/\\") || coretypes.ValidateSpaceID(group.SpaceID) != nil {
		return PrivateGroupContact{}, facade.ErrBadRequest
	}
	if err = accountguard.CheckRequiredUID(uid); err != nil {
		return PrivateGroupContact{}, err
	}
	db, err := facade.GetSneatDB(ctx)
	if err != nil {
		return PrivateGroupContact{}, err
	}
	var result PrivateGroupContact
	err = db.RunReadwriteTransaction(ctx, func(cctx context.Context, tx dal.ReadwriteTransaction) error {
		result = PrivateGroupContact{}
		cctx = dal.NewContextWithTransaction(cctx, tx)
		space, e := verifyPrivateGroup(cctx, tx, owner, group)
		if e != nil {
			return e
		}
		user := dbo4userus.NewUserEntry(uid)
		module := dal4contactus.NewContactusSpaceEntry(space.ID)
		if e = tx.GetMulti(cctx, []record.Record{user.Record, module.Record}); e != nil {
			return e
		}
		if user.Data.Validate() != nil || user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" || user.Data.BootstrapMarker != "" || !c.IsCanonicalAccountContinuityID(user.Data.AccountContinuityID) {
			return c.ErrPrivateMembershipMerged
		}
		if slices.Contains(user.Data.SpaceIDs, string(space.ID)) || user.Data.GetUserSpaceInfoByID(space.ID) != nil {
			return c.ErrPrivateMembershipAmbiguous
		}
		contactID, key := privateGroupContactIdentity(space.ID, uid)
		for id, brief := range module.Data.Contacts {
			if brief != nil && brief.UserID == uid && id != contactID {
				return c.ErrPrivateMembershipAmbiguous
			}
		}
		var prepared privateGroupContactPreparation
		reservation := record.NewRecordWithData(key, &prepared)
		if e = tx.Get(cctx, reservation); e != nil && !record.IsNotFound(e) {
			return e
		}
		contact := dal4contactus.NewContactEntry(space.ID, contactID)
		if e = tx.Get(cctx, contact.Record); e != nil && !record.IsNotFound(e) {
			return e
		}
		if e = checkPrivateGroupContactUniqueness(cctx, tx, space.ID, uid, contactID, contact.Record.Exists() && contact.Data.UserID == uid); e != nil {
			return e
		}
		if reservation.Exists() {
			if prepared.Version != 1 || prepared.SpaceID != space.ID || prepared.LineageID != space.Data.LineageID || prepared.UID != uid || prepared.ContactID != contactID || prepared.AccountContinuityID != user.Data.AccountContinuityID || prepared.CreatedAtUTC.IsZero() || !contact.Record.Exists() || contact.Data.Validate() != nil || contact.Data.Status != dbmodels.StatusActive || (contact.Data.UserID != "" && contact.Data.UserID != uid) || len(contact.Data.Accounts) != 0 || len(contact.Data.Emails) != 0 || len(contact.Data.Phones) != 0 {
				return c.ErrPrivateMembershipAmbiguous
			}
			if contact.Data.UserID == "" && (slices.Contains(space.Data.UserIDs, uid) || slices.Contains(module.Data.UserIDs, uid)) {
				return c.ErrPrivateMembershipAmbiguous
			}
			brief := module.Data.Contacts[contactID]
			if brief == nil || brief.UserID != contact.Data.UserID || !reflect.DeepEqual(brief.Roles, contact.Data.Roles) || brief.Joined != contact.Data.Joined || (contact.Data.UserID == "" && (brief.Joined || len(brief.Roles) != 0)) {
				return c.ErrPrivateMembershipAmbiguous
			}
			result = PrivateGroupContact{ContactID: contactID, AccountContinuityID: prepared.AccountContinuityID}
			return nil
		}
		if contact.Record.Exists() || module.Data.Contacts[contactID] != nil || slices.Contains(space.Data.UserIDs, uid) || slices.Contains(module.Data.UserIDs, uid) {
			return c.ErrPrivateMembershipAmbiguous
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		// Name-only display data. No Accounts, communication channels, DOB, address,
		// avatar or personal user-space/index information is copied.
		safe := briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Title: user.Data.GetTitle()}
		contact.Data.ContactBrief = safe
		contact.Data.Gender = dbmodels.GenderUnknown
		contact.Data.AgeGroup = dbmodels.AgeGroupUnknown
		contact.Data.Status = dbmodels.StatusActive
		contact.Data.CreatedAt = now
		contact.Data.CreatedBy = owner.CreatorUserID()
		contact.Data.IncreaseVersion(now, owner.CreatorUserID())
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		// All mutable user input was validated above. This fresh person record
		// uses only its display title and fixed valid neutral/lifecycle fields;
		// existing/stored contacts still receive full validation on every read.
		prepared = privateGroupContactPreparation{Version: 1, SpaceID: space.ID, LineageID: space.Data.LineageID, UID: uid, ContactID: contactID, AccountContinuityID: user.Data.AccountContinuityID, CreatedAtUTC: now}
		// All reads above are complete. These three effects share the owning tx.
		if e = tx.Insert(cctx, reservation); e != nil {
			return e
		}
		if e = tx.Insert(cctx, contact.Record); e != nil {
			return e
		}
		if e = tx.Update(cctx, module.Record.Key(), []update.Update{update.ByFieldPath([]string{"contacts", contactID}, &safe)}); e != nil {
			return e
		}
		result = PrivateGroupContact{ContactID: contactID, AccountContinuityID: prepared.AccountContinuityID}
		return nil
	})
	if err != nil {
		return PrivateGroupContact{}, err
	}
	return result, nil
}
