package facade4contactus

import (
	"slices"

	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
)

// THE ONE ROLE-WRITE PRIMITIVE (invariant 7 of user_binding.go).
//
// A contact's roles live in up to three copies: the contact document, its
// brief in the Space's contactus record (contacts.<id>.roles), and the brief
// of the space on each bound user's record (users/{uid}.spaces[s].roles).
// Every route that writes roles to any copy -- update_contact,
// ensure_space_member (self-join and manager), create_contact and
// create_member, set_contacts_status active and update_contact's brief
// rebuild (restoreBrief), the ending routine (endMemberships, through
// remove_space_member, archive_contact, delete_contact, set_contacts_status
// and update_contact), and Space creation (CreatorRoles) -- computes the new
// value of each copy with a roleWrite: the explicit delta the route grants or
// revokes.
//
//   - An EXISTING copy takes the delta on its own roles (roleWrite.onto). A
//     role the route did not name never moves from one copy to another. A
//     user brief also keeps an authority-conferring role only while both
//     contact copies hold it (roleWrite.ontoUserBrief).
//   - A NEW copy is built from the standing roles of the contact's two copies
//     -- an authority-conferring role only when BOTH copies hold it, so a
//     missing copy holds none -- and then takes the delta (roleWrite.fresh).
//     It is never a copy of one other copy wholesale.
//
// TestRolePersistence_MatchesReviewedSitesAndProducers pins each role assignment,
// field-path/whole-object persistence boundary, and local producer expression.
// It is a review tripwire, not a proof about external callers or dependencies.

// roleCopyKind is the copy of a contact's roles a write lands on.
type roleCopyKind int

const (
	// documentCopy: the contact document's roles.
	documentCopy roleCopyKind = iota
	// briefCopy: the contact's brief in the Space's contactus record.
	briefCopy
	// userBriefCopy: users/{uid}.spaces[s].roles. It holds only user-space
	// roles (userSpaceRolesOf): UserSpaceBrief.Validate rejects any other.
	userBriefCopy
)

// roleWrite is the explicit delta a route grants and revokes.
type roleWrite struct {
	grant, revoke []string
}

// revokeAuthority is the write of the ending routine: every
// authority-conferring role leaves the copy.
var revokeAuthority = roleWrite{revoke: facade4invitus.AuthorityConferringSpaceMemberRoles}

// onto returns the roles an EXISTING copy of kind holds after the write: its
// own roles minus revoke, plus each granted role it lacks, in order. A user
// brief takes only the user-space roles of grant. Always a new slice.
func (w roleWrite) onto(kind roleCopyKind, roles []string) []string {
	grant := w.grant
	if kind == userBriefCopy {
		grant = userSpaceRolesOf(grant)
	}
	result := slices.DeleteFunc(slices.Clone(roles), func(role string) bool { return slices.Contains(w.revoke, role) })
	for _, role := range grant {
		if !slices.Contains(result, role) {
			result = append(result, role)
		}
	}
	return result
}

// ontoUserBrief returns the roles an EXISTING user brief holds after the
// write (onto), keeping an authority-conferring role only when the contact's
// two copies after the write (document and brief; nil for a missing one) both
// hold it: the user record never confers more authority than the contact does
// (the STALE_PRIVILEGE class of the audit plan). It only ever drops such a
// role; it never adds one the write did not grant.
func (w roleWrite) ontoUserBrief(userRoles, document, brief []string) []string {
	return slices.DeleteFunc(w.onto(userBriefCopy, userRoles), func(role string) bool {
		return facade4invitus.IsAuthorityConferringSpaceMemberRole(role) &&
			(!slices.Contains(document, role) || !slices.Contains(brief, role))
	})
}

// fresh returns the roles a NEW copy of kind is built with from the
// contact's two copies (document and brief; nil for a missing one): their
// standing roles, then the write (onto). A contact brief stands on every role
// of the document but an authority-conferring one the brief does not hold too;
// a user brief stands on standingRoles.
func (w roleWrite) fresh(kind roleCopyKind, document, brief []string) []string {
	if kind == userBriefCopy {
		return w.onto(kind, standingRoles(document, brief))
	}
	return w.onto(kind, slices.DeleteFunc(slices.Clone(document), func(role string) bool {
		return facade4invitus.IsAuthorityConferringSpaceMemberRole(role) && !slices.Contains(brief, role)
	}))
}

// standingRoles are the user-space roles a contact gives its user's brief of
// the space when its two copies may have drifted: the document's
// (userSpaceRolesOf), or the brief's when the document has none; an
// authority-conferring role only when both copies hold it (invariant 4).
func standingRoles(documentRoles, briefRoles []string) []string {
	roles := userSpaceRolesOf(documentRoles)
	if len(roles) == 0 {
		roles = userSpaceRolesOf(briefRoles)
	}
	return slices.DeleteFunc(roles, func(role string) bool {
		return facade4invitus.IsAuthorityConferringSpaceMemberRole(role) &&
			(!slices.Contains(documentRoles, role) || !slices.Contains(briefRoles, role))
	})
}

// CreatorRoles are the roles of both new copies (document and brief) of the
// contact a Space is created with: the roles spaceus grants its creator, plus
// member. Space creation (contactusext) builds both copies from this one
// value, so they agree from the first write.
func CreatorRoles(granted []string) []string {
	return roleWrite{grant: append(slices.Clone(granted), const4contactus.SpaceMemberRoleMember)}.fresh(documentCopy, nil, nil)
}
