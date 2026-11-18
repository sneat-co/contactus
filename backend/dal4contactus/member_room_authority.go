package dal4contactus

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	core "github.com/sneat-co/sneat-go-core"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// ErrMemberRoomAuthorityDenied means membership is contradictory, unavailable,
// ended or invalid. It must not be treated as verified nonmembership.
var ErrMemberRoomAuthorityDenied = errors.New("member room authority denied")

// MemberRoomAuthority is a detached read projection, not an enrollment or an
// event-role grant. On success Member=false is verified nonmembership; on error
// the result is always zero and must never enable an outsider fallback.
type MemberRoomAuthority struct {
	ContactID                         string
	Member, Contributor, Owner, Admin bool
}

// ReadMemberRoomAuthority resolves a UID through the supplied session only.
// Callers requiring an atomic decision must supply their transaction. No
// transaction assertion, repair, enrollment, or global database read occurs.
// Contact/module member, contributor, owner and admin facts must agree; other
// roles and ordering are ignored. The user's legacy Space roles additionally cap
// elevated privileges and cannot create privileges absent from current contacts.
func ReadMemberRoomAuthority(ctx context.Context, session dal.ReadSession, spaceID coretypes.SpaceID, userID string) (MemberRoomAuthority, error) {
	return readMemberRoomAuthority(ctx, session, spaceID, userID, nil)
}

// RequireCurrentMemberRole proves the requested role on all three membership
// projections in the caller's transaction. expectedEpoch identifies the original
// trusted Space incarnation; it must come from independent provisioning evidence.
// The calling service owns the choice and write protection of the role.
func RequireCurrentMemberRole(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, expectedEpoch, userID, role string) error {
	if !dbo4spaceus.IsValidSpaceLifecycleEpoch(expectedEpoch) || role == "" || strings.TrimSpace(role) != role {
		return ErrMemberRoomAuthorityDenied
	}
	member, err := readMemberRoomAuthority(ctx, tx, spaceID, userID, &memberRoleRequirement{role: role, epoch: expectedEpoch})
	if err != nil {
		return err
	}
	if !member.Member {
		return ErrMemberRoomAuthorityDenied
	}
	return nil
}

type memberRoleRequirement struct {
	epoch, role string
}

func readMemberRoomAuthority(ctx context.Context, session dal.ReadSession, spaceID coretypes.SpaceID, userID string, required *memberRoleRequirement) (MemberRoomAuthority, error) {
	var empty MemberRoomAuthority
	if session == nil || coretypes.ValidateSpaceID(spaceID) != nil || userID == "" || strings.TrimSpace(userID) != userID || strings.ContainsAny(userID, "/\\") {
		return empty, ErrMemberRoomAuthorityDenied
	}
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	user := dbo4userus.NewUserEntry(userID)
	module := NewContactusSpaceEntry(spaceID)
	if err := session.GetMulti(ctx, []record.Record{space.Record, user.Record, module.Record}); err != nil {
		return empty, err
	}
	if !space.Record.Exists() || !user.Record.Exists() || !module.Record.Exists() || space.Data.Status != dbmodels.StatusActive || user.Data.Status != dbmodels.StatusActive || user.Data.MergedIntoUserID != "" {
		return empty, ErrMemberRoomAuthorityDenied
	}
	userBrief := user.Data.GetUserSpaceInfoByID(spaceID)
	var userRoles []string
	if userBrief != nil {
		userRoles = userBrief.Roles
	}
	if endedRoomMembership(userRoles) {
		return empty, ErrMemberRoomAuthorityDenied
	}
	var contactID string
	for id, brief := range module.Data.Contacts {
		if brief == nil || brief.UserID != userID {
			continue
		}
		if contactID != "" || !core.IsAlphanumericOrUnderscore(id) {
			return empty, ErrMemberRoomAuthorityDenied
		}
		contactID = id
	}
	parent := NewContactKey(spaceID, "unused").Parent()
	query := dal.From(dal.NewCollectionRef(const4contactus.ContactsCollection, "c", parent)).NewQuery().
		WhereField("userID", dal.Equal, userID).Limit(2).SelectIntoRecord(func() record.Record {
		return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, parent), new(dbo4contactus.ContactDbo))
	})
	rows, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, session)
	if err != nil {
		return empty, err
	}
	memberClaim := slices.Contains(space.Data.UserIDs, userID) || slices.Contains(user.Data.SpaceIDs, string(spaceID)) || userBrief != nil
	if contactID == "" {
		if len(rows) != 0 || memberClaim {
			return empty, ErrMemberRoomAuthorityDenied
		}
		return empty, nil
	}
	contact := NewContactEntry(spaceID, contactID)
	if len(rows) != 1 || rows[0].Key().String() != contact.Key.String() {
		return empty, ErrMemberRoomAuthorityDenied
	}
	if err = session.Get(ctx, contact.Record); err != nil {
		return empty, err
	}
	brief := module.Data.Contacts[contactID]
	if !contact.Record.Exists() || contact.Data.UserID != userID || contact.Data.Status != dbmodels.StatusActive || endedRoomMembership(contact.Data.Roles) || endedRoomMembership(brief.Roles) {
		return empty, ErrMemberRoomAuthorityDenied
	}
	for _, role := range []string{const4contactus.SpaceMemberRoleMember, const4contactus.SpaceMemberRoleContributor, const4contactus.SpaceMemberRoleOwner, const4contactus.SpaceMemberRoleAdmin} {
		if slices.Contains(contact.Data.Roles, role) != slices.Contains(brief.Roles, role) {
			return empty, ErrMemberRoomAuthorityDenied
		}
	}
	// Missing epochs/module.userIDs are legacy metadata, not an enrollment gate.
	for _, epoch := range []string{contact.Data.MembershipGeneration, contact.Data.BindingGeneration} {
		if epoch != "" {
			if err = (contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: contactID, MembershipGeneration: epoch, BindingGeneration: epoch, Status: "active", ObservedAt: time.Now().UTC()}).Validate(); err != nil {
				return empty, ErrMemberRoomAuthorityDenied
			}
		}
	}
	if !slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleMember) {
		if memberClaim || slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleContributor) || slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleOwner) || slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleAdmin) {
			return empty, ErrMemberRoomAuthorityDenied
		}
		return MemberRoomAuthority{ContactID: contactID}, nil
	}
	if !slices.Contains(space.Data.UserIDs, userID) || !slices.Contains(user.Data.SpaceIDs, string(spaceID)) || userBrief == nil || userBrief.UserContactID != contactID || !slices.Contains(userRoles, const4contactus.SpaceMemberRoleMember) {
		return empty, ErrMemberRoomAuthorityDenied
	}
	if required != nil {
		if space.Data.LifecycleEpoch != required.epoch || userBrief.Status != dbmodels.StatusActive {
			return empty, ErrMemberRoomAuthorityDenied
		}
		for _, roles := range [][]string{userRoles, brief.Roles, contact.Data.Roles} {
			index := slices.Index(roles, required.role)
			if index < 0 || slices.Contains(roles[index+1:], required.role) {
				return empty, ErrMemberRoomAuthorityDenied
			}
		}
	}
	return MemberRoomAuthority{
		ContactID: contactID, Member: true,
		Contributor: slices.Contains(userRoles, const4contactus.SpaceMemberRoleContributor) && slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleContributor),
		Owner:       slices.Contains(userRoles, const4contactus.SpaceMemberRoleOwner) && slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleOwner),
		Admin:       slices.Contains(userRoles, const4contactus.SpaceMemberRoleAdmin) && slices.Contains(contact.Data.Roles, const4contactus.SpaceMemberRoleAdmin),
	}, nil
}

func endedRoomMembership(roles []string) bool {
	return slices.Contains(roles, const4contactus.SpaceMemberRoleExcluded) || slices.Contains(roles, const4contactus.SpaceMemberRoleExMember)
}
