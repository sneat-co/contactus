package facade4contactus

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

type mutationReciprocal struct {
	c.PrivateMembershipReciprocalSnapshot
}

func (r mutationReciprocal) ReadReciprocalMembershipInSession(context.Context, dal.ReadTransaction, coretypes.SpaceID, string) (c.PrivateMembershipReciprocalSnapshot, error) {
	return r.PrivateMembershipReciprocalSnapshot, nil
}

func privateMutationFixture(t *testing.T) (facade.ContextWithUser, dal.DB, c.PrivateMembershipMutationRequest) {
	t.Helper()
	ctx, db := newMembershipFixture(t, true)
	const gate = "native_private_mutation_test"
	r := c.PrivateMembershipMutationRequest{Action: c.PrivateMembershipMutationAdmit, SpaceID: testSpaceID, InviteGate: gate, ActorUID: membershipTargetID, AccountContinuityID: strings.Repeat("a", 32), ContactID: membershipContactID, SubjectKind: c.PrivateMembershipSubjectMember, Roles: []string{"member"}, MembershipGeneration: strings.Repeat("b", 32), BindingGeneration: strings.Repeat("c", 32), AuthorityEventID: "private_mutation_admit", OccurredAt: time.Date(2026, 11, 12, 7, 0, 0, 123, time.UTC)}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if e := tx.Update(ctx, dbo4spaceus.NewSpaceEntry(testSpaceID).Record.Key(), []update.Update{update.ByFieldName("inviteGate", gate), update.ByFieldName("lifecycleEpoch", strings.Repeat("d", 32))}); e != nil {
			return e
		}
		if e := tx.Update(ctx, dbo4userus.NewUserEntry(membershipTargetID).Record.Key(), []update.Update{update.ByFieldName("accountContinuityId", r.AccountContinuityID)}); e != nil {
			return e
		}
		return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(testSpaceID), []update.Update{update.ByFieldName("privateMembershipGate", gate)})
	}))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := (&dal4contactus.PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, tx, r)
		if e != nil {
			return e
		}
		return p.Apply(ctx, tx)
	}))
	return userCtx(ctx, membershipTargetID), db, r
}
func verifyPrivateMutation(t *testing.T, ctx context.Context, db dal.DB, r c.PrivateMembershipMutationRequest) {
	t.Helper()
	reciprocal := mutationReciprocal{c.PrivateMembershipReciprocalSnapshot{SpaceID: r.SpaceID, ActorUID: r.ActorUID, AccountContinuityID: r.AccountContinuityID, ContactID: r.ContactID, SubjectKind: r.SubjectKind, Roles: r.Roles, MembershipGeneration: r.MembershipGeneration, BindingGeneration: r.BindingGeneration, AuthorityEventID: r.AuthorityEventID, Active: true}}
	authority := facade4spaceus.NewPrivateMembershipProofAuthority(facade4spaceus.PrivateMembershipProofAuthorityConfig{ContactContinuityReader: &dal4contactus.PrivateMembership{}, ReciprocalReader: reciprocal, ForbidUserSpaceBriefs: true})
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := authority.VerifyPrivateMembershipInSession(ctx, tx, c.PrivateMembershipProofRequest{SpaceID: r.SpaceID, ActorUID: r.ActorUID, ContactID: r.ContactID, ExpectedGate: r.InviteGate})
		if e == nil {
			require.True(t, p.IsVerifiedByCore())
		}
		return e
	}))
}
func privateMutationSnapshot(t *testing.T, ctx context.Context, db dal.DB) string {
	t.Helper()
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID)
	contact := dal4contactus.NewContactEntry(testSpaceID, membershipContactID)
	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	user := dbo4userus.NewUserEntry(membershipTargetID)
	require.NoError(t, db.GetMulti(ctx, []record.Record{module.Record, contact.Record, space.Record, user.Record}))
	raw, e := json.Marshal([]any{module.Data, contact.Data, space.Data, user.Data})
	require.NoError(t, e)
	return string(raw)
}
func TestPrivateMembershipGenericMutationsRefuseWithoutLeak(t *testing.T) {
	for _, action := range []string{"create_contact", "create_member", "update", "add_channel", "update_channel", "delete_channel", "status", "delete", "archive", "remove_member"} {
		t.Run(action, func(t *testing.T) {
			ctx, db, r := privateMutationFixture(t)
			verifyPrivateMutation(t, ctx, db, r)
			before := privateMutationSnapshot(t, ctx, db)
			contactReq := dto4contactus.ContactRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ContactID: membershipContactID}
			channel := dto4contactus.CommChannelRequest{ContactRequest: contactReq, ChannelType: with.CommChannelTypeEmail, ChannelID: "private@example.test"}
			var err error
			switch action {
			case "create_contact":
				req := newContactRequest(&person.NameFields{FirstName: "Private", LastName: "Handle"})
				req.Accounts = []string{"email:private@example.test"}
				_, err = CreateContact(ctx, false, req)
			case "create_member":
				req := newContactRequest(&person.NameFields{FirstName: "Private", LastName: "Member"})
				req.Person.Accounts = []string{"email:private@example.test"}
				_, err = CreateMember(ctx, dal4contactus.CreateMemberRequest{SpaceRequest: req.SpaceRequest, CreatePersonRequest: *req.Person})
			case "update":
				_, _, _, err = UpdateContact(ctx, dto4contactus.UpdateContactRequest{ContactRequest: contactReq, Names: &person.NameFields{FirstName: "changed"}})
			case "add_channel":
				err = AddCommChannel(ctx, dto4contactus.AddCommChannelRequest{CommChannelRequest: channel, Type: "personal"})
			case "update_channel":
				err = UpdateCommChannel(ctx, dto4contactus.UpdateCommChannelRequest{CommChannelRequest: channel})
			case "delete_channel":
				err = DeleteCommChannel(ctx, channel)
			case "status":
				err = SetContactsStatus(ctx, dto4contactus.SetContactsStatusRequest{ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: contactReq.SpaceRequest, ContactIDs: []string{membershipContactID}}, Status: "archived"})
			case "delete":
				err = DeleteContact(ctx, contactReq)
			case "archive":
				err = ArchiveContact(ctx, contactReq)
			case "remove_member":
				err = RemoveSpaceMember(ctx, contactReq)
			}
			require.ErrorIs(t, err, facade.ErrForbidden)
			require.Equal(t, before, privateMutationSnapshot(t, ctx, db))
			require.NotContains(t, privateMutationSnapshot(t, ctx, db), "private@example.test")
			verifyPrivateMutation(t, ctx, db, r)
		})
	}
}
