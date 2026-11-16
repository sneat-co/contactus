package facade4contactus

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// ArchiveContact archives a space contact: exactly set_contacts_status
// archived for that one contact (status "archived" on it and its child
// cascade, its brief removed, every membership among them ended by
// endMemberships), behind this route's own gate (validateContactArchive).
//
// It used to drop the "member" role and keep the contact active with its
// brief, still bound to the user, in the module record -- a brief any member
// could then aim an invite at to bring the evicted user back (Carbon review
// B1, round 3). No reason for the difference was recorded: the commit that
// made this route work left "the product question" open, and no client calls
// it (the frontend archives through set_contacts_status).
func ArchiveContact(ctx facade.ContextWithUser, request dto4contactus.ContactRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}
	return dal4contactus.RunContactusSpaceWorker(ctx, request.SpaceRequest,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) (err error) {
			return archiveContactTxWorker(ctx, tx, params, request.ContactID)
		},
	)
}

func archiveContactTxWorker(
	ctx context.Context, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams, contactID string,
) (err error) {
	if err = params.GetRecords(ctx, tx); err != nil {
		return err
	}
	if err = dal4contactus.ValidateCallerBindings(ctx, tx, params.Space.ID, params.SpaceModuleEntry.Data, params.UserID()); err != nil {
		return err
	}
	topContacts, cascade, err := collectContactsForStatusChange(ctx, tx, params.Space.ID, []string{contactID})
	if err != nil {
		return err
	}
	if err = validateContactArchive(params, topContacts[0]); err != nil {
		return err
	}
	return changeContactsStatus(ctx, tx, params, topContacts, cascade, dbmodels.StatusArchived)
}

// validateContactArchive gates archiving by the caller's own authority in the
// space -- over the requested contact whether or not it is bound, on top of
// the per-contact gate endMemberships applies to every bound contact of the
// cascade -- mirroring ensureSpaceMemberTx's SpaceMembershipByManager branch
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
//     package. Its add side is gated by callerAuthority.CanManage
//     (owner/admin/contributor/creator, the shared authority table), and
//     dto4contactus.SetRolesRequest.Validate refuses remove:["member"]
//     outright -- "use remove_member endpoint to remove members from space".
//     archive_contact was the third, ungated door to the same mutation.
//   - It is not an escalation. "member" is not in
//     facade4invitus.AuthorityConferringSpaceMemberRoles, so no arrangement of
//     removals grants the caller anything.
//   - A caller with no brief in this space resolves to a nil callerBrief, which
//     callerAuthority.CanManage rejects. The gate fails closed.
//
// SELF-ARCHIVE IS ALLOWED (targetIsCaller). Archiving a contact bound to a
// user ends that user's membership: the space is dropped from their user
// record and they leave space.Data.UserIDs, exactly as remove_space_member
// does (endMemberships). So self-archive IS "leave
// the space", and access does not come back if the contact is reactivated
// (re-admission goes through an invite). The exemption is safe for the same
// reason self-removal is: it can only ever revoke the caller's OWN access, and
// it matches the targetIsCaller exemption validateContactRoleWrite grants.
// Archiving the space's last user is refused (refuseEmptyingSpace). Both paths
// resolve the caller through the single callerAuthorityOverContact helper, so
// the two gates cannot drift apart.
func validateContactArchive(params *dal4contactus.ContactusSpaceWorkerParams, contact dal4contactus.ContactEntry) error {
	return authorizeMembershipChange(params, contact, true)
}
