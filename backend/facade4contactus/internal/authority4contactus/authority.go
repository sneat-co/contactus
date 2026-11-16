// Package authority4contactus is the one resolution of a caller's authority
// in a Space (invariant 6 of facade4contactus/user_binding.go), in a package
// of its own so that the compiler enforces it.
//
// ResolveCaller returns a Caller: an opaque value whose fields are unexported
// and which holds no brief, only what was derived from the caller's brief.
// Code outside this package (every gate of facade4contactus) can therefore
// read a caller's authority only through Caller's methods; reading the raw
// roles of a caller's brief, or handing a gate something other than a
// resolved Caller, does not compile.
package authority4contactus

import (
	"slices"
	"strings"

	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
)

// Binding is the user a contact is bound to, as each of its two copies says:
// the contact document's userID and its brief's (in the Space's contactus
// record). They agree outside old data. It is THE answer to "which user is
// this contact bound to" (invariant 4).
type Binding struct{ document, brief string }

// BindingOf reads both copies of contact's binding.
func BindingOf(module *dbo4contactus.ContactusSpaceDbo, contact dal4contactus.ContactEntry) Binding {
	b := Binding{document: contact.Data.UserID}
	if brief := module.GetContactBriefByContactID(contact.ID); brief != nil {
		b.brief = brief.UserID
	}
	return b
}

// UserIDs are the distinct users the copies name, the document's first:
// none, one, or two for a split binding.
func (b Binding) UserIDs() []string {
	var ids []string
	for _, id := range []string{b.document, b.brief} {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// IsBound: some copy names a user.
func (b Binding) IsBound() bool { return len(b.UserIDs()) > 0 }

// OwnedBy: the contact is userID's own -- some copy names userID and no copy
// names anyone else.
func (b Binding) OwnedBy(userID string) bool {
	return userID != "" && slices.Equal(b.UserIDs(), []string{userID})
}

// NamesAnotherUser: some copy names a user other than userID, so the contact
// is protected from userID.
func (b Binding) NamesAnotherUser(userID string) bool {
	return slices.ContainsFunc(b.UserIDs(), func(id string) bool { return id != userID })
}

// ContactIDsBoundToUser returns the ids of every brief bound to userID,
// LEAST authority first, then by id: the same order facade4invitus resolves a
// caller in. There is at most one outside old data. An empty userID matches
// nothing. It returns ids only, never a brief.
func ContactIDsBoundToUser(module *dbo4contactus.ContactusSpaceDbo, userID string) []string {
	if userID == "" {
		return nil
	}
	var ids []string
	for id, brief := range module.Contacts {
		if brief.UserID == userID {
			ids = append(ids, id)
		}
	}
	sortLeastAuthorityFirst(module, ids)
	return ids
}

// sortLeastAuthorityFirst sorts the ids of briefs in module least authority
// first (no elevated role before one, no management authority before it, by
// authorityRoles, so a brief holding excluded or ex-member comes first), then
// by id.
func sortLeastAuthorityFirst(module *dbo4contactus.ContactusSpaceDbo, ids []string) {
	slices.SortFunc(ids, func(a, b string) int {
		// Revocation and membership eligibility outrank alphabetical ties.
		if c := compareFalseFirst(!HoldsEndedRole(module.Contacts[a].Roles), !HoldsEndedRole(module.Contacts[b].Roles)); c != 0 {
			return c
		}
		if c := compareFalseFirst(module.Contacts[a].IsSpaceMember(), module.Contacts[b].IsSpaceMember()); c != 0 {
			return c
		}
		ar, br := authorityRoles(module.Contacts[a]), authorityRoles(module.Contacts[b])
		if c := compareFalseFirst(facade4invitus.HasElevatedSpaceMemberRole(ar), facade4invitus.HasElevatedSpaceMemberRole(br)); c != 0 {
			return c
		}
		if c := compareFalseFirst(facade4invitus.HasSpaceManagementAuthority(ar), facade4invitus.HasSpaceManagementAuthority(br)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
}

func compareFalseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	default:
		return 1
	}
}

// authorityRoles are the roles brief confers authority by (invariant 3):
// none for a missing brief or one holding excluded or ex-member, its roles
// otherwise. Unexported: no code outside this package turns a brief into
// authority.
func authorityRoles(brief *briefs4contactus.ContactBrief) []string {
	if brief == nil || HoldsEndedRole(brief.Roles) {
		return nil
	}
	return brief.Roles
}

// HoldsEndedRole reports whether roles hold excluded or ex-member.
func HoldsEndedRole(roles []string) bool {
	return slices.ContainsFunc(roles, IsEndedRole)
}

// IsEndedRole: role is excluded or ex-member.
func IsEndedRole(role string) bool {
	return role == const4contactus.SpaceMemberRoleExcluded || role == const4contactus.SpaceMemberRoleExMember
}

// Caller is a caller's authority in a Space, resolved once (ResolveCaller).
// Its fields are unexported and it holds no brief: a gate reads it only
// through its methods.
type Caller struct {
	contactID      string
	roles          []string
	member         bool
	ended          bool
	targetIsCaller bool
}

// ResolveCaller is THE one resolution of a caller's authority in a Space
// (invariant 6): the caller's own brief, read into a Caller, and whether
// target, when given, IS the caller's own.
//
// The caller's contacts are the briefs bound to the caller, plus target when
// the caller owns it (Binding.OwnedBy: its document names the caller and its
// brief names nobody). A target naming another user on either copy is not the
// caller's and its brief adds nothing to the caller's authority, even when the
// brief names the caller (invariant 4). Authority is the LEAST of the caller's
// contacts (sortLeastAuthorityFirst), so a brief holding excluded or ex-member
// wins and confers nothing, and a stale elevated duplicate never passes a gate
// by luck of map order.
func ResolveCaller(module *dbo4contactus.ContactusSpaceDbo, callerUserID string, target *dal4contactus.ContactEntry) Caller {
	var caller Caller
	ids := ContactIDsBoundToUser(module, callerUserID)
	if target != nil {
		binding := BindingOf(module, *target)
		caller.targetIsCaller = binding.OwnedBy(callerUserID)
		switch {
		case binding.NamesAnotherUser(callerUserID):
			ids = slices.DeleteFunc(ids, func(id string) bool { return id == target.ID })
		case caller.targetIsCaller && module.HasContact(target.ID) && !slices.Contains(ids, target.ID):
			ids = append(ids, target.ID)
			sortLeastAuthorityFirst(module, ids)
		}
	}
	if len(ids) > 0 {
		brief := module.Contacts[ids[0]]
		caller.contactID = ids[0]
		caller.roles = slices.Clone(authorityRoles(brief))
		caller.ended = HoldsEndedRole(brief.Roles)
		caller.member = !caller.ended && brief.IsSpaceMember()
	}
	return caller
}

// ContactID is the id of the caller's own contact the authority was read
// from, "" when the caller has none. It is an id, not a brief: create_contact
// needs it to relate a new contact to the caller's.
func (c Caller) ContactID() string { return c.contactID }

// Roles are the roles the caller's brief confers authority by: none when it
// holds excluded or ex-member (invariant 3). Always a new slice.
func (c Caller) Roles() []string { return slices.Clone(c.roles) }

// HasRole reports whether the caller's authority roles hold role.
func (c Caller) HasRole(role string) bool { return slices.Contains(c.roles, role) }

// CanManage: the caller may manage the Space's membership (the shared
// authority table: owner, admin, creator, contributor).
func (c Caller) CanManage() bool { return facade4invitus.HasSpaceManagementAuthority(c.roles) }

// IsElevated: the caller holds owner, admin or creator.
func (c Caller) IsElevated() bool { return facade4invitus.HasElevatedSpaceMemberRole(c.roles) }

// IsMember: the caller's brief holds a member role and neither excluded nor
// ex-member.
func (c Caller) IsMember() bool { return c.member }

// Ended: the caller's brief holds excluded or ex-member.
func (c Caller) Ended() bool { return c.ended }

// TargetIsCaller: the target contact given to ResolveCaller is the caller's
// own (Binding.OwnedBy).
func (c Caller) TargetIsCaller() bool { return c.targetIsCaller }
