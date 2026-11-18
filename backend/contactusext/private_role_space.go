package contactusext

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/strongoapp/person"
)

var generateRoleContactID = person.GenerateIDFromNameOrRandom

var ErrPrivateSpaceConflict = errors.New("private Space identity or membership conflicts with trusted provisioning")

// PrivateRoleSpace is trusted operator configuration. It is never decoded by a
// public handler. An empty original epoch requests a fresh Space; an existing
// Space may only be checked against a previously committed epoch.
type PrivateRoleSpace struct {
	SpaceID                coretypes.SpaceID
	Title, FounderID, Role string
	OwnerIDs               []string
	OriginalEpoch          string
}

// ProvisionPrivateRoleSpace atomically creates a native private group and the
// selected membership grants, or verifies a prior operation without repairing
// it. The caller must retain the returned lifecycle epoch as trusted config.
func ProvisionPrivateRoleSpace(ctx context.Context, db dal.DB, plan PrivateRoleSpace) (string, error) {
	if db == nil || !facade4invitus.IsServerAssignedSpaceRole(plan.SpaceID, plan.Role) || plan.Title == "" || !validProvisionUser(plan.FounderID) || len(plan.OwnerIDs) != 2 || !slices.Contains(plan.OwnerIDs, plan.FounderID) {
		return "", ErrPrivateSpaceConflict
	}
	if plan.OriginalEpoch != "" && dbo4spaceus.ValidateSpaceLifecycleEpoch(plan.OriginalEpoch) != nil {
		return "", ErrPrivateSpaceConflict
	}
	for i, uid := range plan.OwnerIDs {
		if !validProvisionUser(uid) || slices.Contains(plan.OwnerIDs[:i], uid) {
			return "", ErrPrivateSpaceConflict
		}
	}
	var epoch string
	err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		space := dbo4spaceus.NewSpaceEntry(plan.SpaceID)
		err := tx.Get(ctx, space.Record)
		if err == nil {
			if plan.OriginalEpoch == "" || space.Data.LifecycleEpoch != plan.OriginalEpoch || space.Data.Title != plan.Title || space.Data.CreatedBy != plan.FounderID || space.Data.Type != coretypes.SpaceTypeGroup || space.Data.PublicSlug != nil || space.Data.ParentSpaceID != "" || space.Data.InviteGate != "" {
				return ErrPrivateSpaceConflict
			}
			epoch = plan.OriginalEpoch
			return verifyPrivateRoleSpace(ctx, tx, plan)
		}
		if !record.IsNotFound(err) {
			return err
		}
		if plan.OriginalEpoch != "" {
			return ErrPrivateSpaceConflict
		}
		epoch, err = createPrivateRoleSpace(ctx, tx, plan)
		return err
	})
	if err != nil {
		return "", err
	}
	return epoch, nil
}

func validProvisionUser(uid string) bool {
	return uid != "" && len(uid) <= 128 && uid == strings.TrimSpace(uid) && !strings.ContainsAny(uid, "/\\")
}

func createPrivateRoleSpace(ctx context.Context, tx dal.ReadwriteTransaction, plan PrivateRoleSpace) (string, error) {
	// Firestore permits descendants to outlive a removed parent. A fresh Space
	// must not inherit even an unindexed contact from an earlier incarnation.
	parent := dal4contactus.NewContactusSpaceEntry(plan.SpaceID).Key
	from := dal.From(dal.NewCollectionRef(const4contactus.ContactsCollection, "c", parent))
	q := from.NewQuery().Limit(1).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, parent), new(dbo4contactus.ContactDbo))
	})
	orphaned, err := dal.ExecuteQueryAndReadAllToRecords(ctx, q, tx)
	if err != nil {
		return "", err
	}
	if len(orphaned) != 0 {
		return "", ErrPrivateSpaceConflict
	}
	users := make(map[string]dbo4userus.UserEntry)
	for _, uid := range plan.OwnerIDs {
		user := dbo4userus.NewUserEntry(uid)
		if err := tx.Get(ctx, user.Record); err != nil {
			return "", err
		}
		if user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" || user.Data.GetUserSpaceInfoByID(plan.SpaceID) != nil || slices.Contains(user.Data.SpaceIDs, string(plan.SpaceID)) {
			return "", ErrPrivateSpaceConflict
		}
		users[uid] = user
	}
	founder := users[plan.FounderID]
	params := facade4spaceus.CreateSpaceParams{User: founder, Changes: new(record.Changes)}
	now := time.Now().UTC()
	req := dto4spaceus.CreateSpaceRequest{Type: coretypes.SpaceTypeGroup, Title: plan.Title}
	if err := req.Validate(); err != nil {
		return "", err
	}
	if err := facade4spaceus.CreateSpaceTxWorker(ctx, tx, now, req, &params); err != nil {
		return "", err
	}
	if !params.Created || params.Space.ID != plan.SpaceID || params.Space.Data.InviteGate != "" {
		return "", ErrPrivateSpaceConflict
	}

	var module *dbo4contactus.ContactusSpaceDbo
	var creator *dbo4contactus.ContactDbo
	for _, r := range params.RecordsToInsert() {
		switch data := r.Data().(type) {
		case *dbo4contactus.ContactusSpaceDbo:
			module = data
		case *dbo4contactus.ContactDbo:
			creator = data
		}
	}
	if module == nil || creator == nil || creator.UserID != plan.FounderID {
		return "", ErrPrivateSpaceConflict
	}
	creatorID, creatorBrief := module.GetContactBriefByUserID(plan.FounderID)
	if creatorID == "" || creatorBrief == nil {
		return "", ErrPrivateSpaceConflict
	}
	for _, uid := range plan.OwnerIDs {
		if uid == plan.FounderID {
			creator.AddRole(plan.Role)
			creatorBrief.AddRole(plan.Role)
			founder.Data.Spaces[string(plan.SpaceID)].Roles = slices.Clone(creator.Roles)
			continue
		}
		user := users[uid]
		contactID, err := generateRoleContactID(user.Data.Names, module.ContactIDs())
		if err != nil {
			return "", err
		}
		brief := user.Data.ContactBrief
		brief.UserID, brief.Joined = uid, true
		brief.Roles = []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleContributor, plan.Role}
		memberRecords, err := newSpaceMemberCreationRecords(plan.SpaceID, contactID, brief, now, plan.FounderID)
		if err != nil {
			return "", err
		}
		module.AddContact(contactID, &brief)
		module.AddUserID(uid)
		params.Space.Data.AddUserID(uid)
		params.QueueForInsert(memberRecords...)
		updates := user.Data.SetSpaceBrief(plan.SpaceID, &dbo4userus.UserSpaceBrief{SpaceBrief: params.Space.Data.SpaceBrief, UserContactID: contactID, Roles: slices.Clone(brief.Roles)})
		if err = user.Data.Validate(); err != nil {
			return "", err
		}
		params.RecordsToUpdate = append(params.RecordsToUpdate, &record.Updates{Record: user.Record, Updates: updates})
	}
	params.RecordsToUpdate = append(params.RecordsToUpdate, &record.Updates{Record: founder.Record, Updates: params.UserUpdates})
	if err := dal.ApplyChanges(ctx, tx, params.Changes); err != nil {
		return "", err
	}
	return params.Space.Data.LifecycleEpoch, nil
}

func verifyPrivateRoleSpace(ctx context.Context, tx dal.ReadTransaction, plan PrivateRoleSpace) error {
	module := dal4contactus.NewContactusSpaceEntry(plan.SpaceID)
	if err := tx.Get(ctx, module.Record); err != nil {
		return err
	}
	for _, brief := range module.Data.Contacts {
		if brief == nil || (slices.Contains(brief.Roles, plan.Role) && !slices.Contains(plan.OwnerIDs, brief.UserID)) {
			return ErrPrivateSpaceConflict
		}
	}
	for _, uid := range plan.OwnerIDs {
		for _, role := range []string{const4contactus.SpaceMemberRoleOwner, plan.Role} {
			if err := dal4contactus.RequireCurrentMemberRole(ctx, tx, plan.SpaceID, plan.OriginalEpoch, uid, role); err != nil {
				return errors.Join(ErrPrivateSpaceConflict, err)
			}
		}
	}
	return nil
}
