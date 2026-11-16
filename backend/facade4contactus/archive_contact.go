package facade4contactus

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// ArchiveContact archives space contact - e.g., hides it from the list of contacts
func ArchiveContact(ctx facade.ContextWithUser, request dto4contactus.ContactRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}

	return dal4contactus.RunContactWorker(ctx, request,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams) (err error) {
			return archiveContactTxWorker(ctx, tx, params)
		},
	)
}

func archiveContactTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactWorkerParams,
) (err error) {
	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}
	if err = validateContactArchive(params); err != nil {
		return err
	}
	// The contact-record write is deliberately left QUEUED rather than issued
	// here. dal4contactus.RunContactWorker calls applyContactUpdates on
	// params.ContactUpdates after EVERY worker returns, so issuing
	// tx.Update(params.Contact.Record.Key(), params.ContactUpdates) here as
	// well writes the same record twice inside one transaction. That was
	// dormant only because removeContactRoles used to queue nothing into
	// ContactUpdates -- which was itself the bug that left the member role on
	// the archived contact document. See
	// TestArchiveContact_WritesContactRecordOnce.
	removeContactRoles(params)
	// Archiving ends the contact's membership, so the bound user loses the
	// space exactly as remove_space_member does it (sneat-go#1399 B3).
	return syncUserSpaceRoles(ctx, tx, params, nil)
}

// validateContactArchive gates archiving by the caller's own authority in the
// space, mirroring ensureSpaceMemberTx's SpaceMembershipByManager branch
// (ensure_space_member.go) -- the ADD side of exactly this mutation.
//
// Until this gate, the only authorisation on POST /v0/contactus/archive_contact
// was dal4spaceus.authorizeSpaceAccess: "the caller is a member of the space".
// That is not enough to decide WHOSE membership may be revoked. Any
// authenticated member could strip "member" from every other contact in the
// space, the owner's included, one call each and with no audit trail --
// roster corruption reachable by an ordinary member. Before the fix in this PR
// that write could never land (the transaction always failed), so making
// archive work is also what makes the hole live; the gate ships in the same
// commit.
//
// Three facts fix the shape of the rule:
//
//   - Revoking membership is a MANAGEMENT operation everywhere else in this
//     package. Its add side is gated by canManageMembership
//     (owner/admin/contributor/creator, the shared authority table), and
//     dto4contactus.SetRolesRequest.Validate refuses remove:["member"]
//     outright -- "use remove_member endpoint to remove members from space".
//     archive_contact was the third, ungated door to the same mutation.
//   - It is not an escalation. "member" is not in
//     facade4invitus.AuthorityConferringSpaceMemberRoles, so no arrangement of
//     removals grants the caller anything.
//   - A caller with no brief in this space resolves to a nil callerBrief, which
//     canManageMembership rejects. The gate fails closed.
//
// SELF-ARCHIVE IS ALLOWED (targetIsCaller). Archiving a contact bound to a
// user ends that user's membership: the space is dropped from their user
// record and they leave space.Data.UserIDs, exactly as remove_space_member
// does (syncUserSpaceRoles -> revokeSpaceAccess). So self-archive IS "leave
// the space", and access does not come back if the contact is reactivated
// (re-admission goes through an invite). The exemption is safe for the same
// reason self-removal is: it can only ever revoke the caller's OWN access, and
// it matches the targetIsCaller exemption validateContactRoleWrite grants.
// Archiving the space's last user is refused (refuseEmptyingSpace). Both paths
// resolve the caller through the single callerAuthorityOverContact helper, so
// the two gates cannot drift apart.
func validateContactArchive(params *dal4contactus.ContactWorkerParams) error {
	return authorizeMembershipChange(params)
}
