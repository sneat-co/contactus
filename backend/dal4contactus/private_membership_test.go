package dal4contactus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

// The reciprocal is an explicit company-participant double, not a claim that
// Contactus implements CM's separate T31 company directory.
type privateReciprocal struct {
	c.PrivateMembershipReciprocalSnapshot
}

func (p *privateReciprocal) ReadReciprocalMembershipInSession(_ context.Context, _ dal.ReadTransaction, _ coretypes.SpaceID, _ string) (c.PrivateMembershipReciprocalSnapshot, error) {
	return p.PrivateMembershipReciprocalSnapshot, nil
}

func privateSeed(t *testing.T) (dal.DB, c.PrivateMembershipMutationRequest) {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	s := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
	s.space.Data.InviteGate = "cm-test-private"
	s.space.Data.LifecycleEpoch = strings.Repeat("1", 32)
	s.space.Data.UserIDs = nil
	s.user.Data.AccountContinuityID = strings.Repeat("2", 32)
	s.user.Data.SpaceIDs = nil
	s.user.Data.Spaces = nil
	s.contact.Data.Accounts = []string{"email:private@example.test"}
	s.contact.Data.Roles = nil
	s.contact.Data.UserID = ""
	s.module.Data.PrivateMembershipGate = "cm-test-private"
	s.module.Data.UserIDs = nil
	s.module.Data.Contacts[authorityContactID].UserID = ""
	s.module.Data.Contacts[authorityContactID].Roles = nil
	s.insert(t, db)
	return db, c.PrivateMembershipMutationRequest{Action: c.PrivateMembershipMutationAdmit, SpaceID: authoritySpaceID, InviteGate: "cm-test-private", ActorUID: authorityUserID, AccountContinuityID: strings.Repeat("2", 32), ContactID: authorityContactID, SubjectKind: c.PrivateMembershipSubjectMember, Roles: []string{"member"}, MembershipGeneration: strings.Repeat("3", 32), BindingGeneration: strings.Repeat("4", 32), AuthorityEventID: "admission1", OccurredAt: time.Date(2026, 11, 12, 6, 0, 0, 0, time.UTC)}
}
func privateApply(db dal.DB, r c.PrivateMembershipMutationRequest) error {
	return db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := (&PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, tx, r)
		if e != nil {
			return e
		}
		return p.Apply(ctx, tx)
	})
}
func privateVerify(db dal.DB, r c.PrivateMembershipMutationRequest) (c.PrivateMembershipProof, error) {
	reciprocal := &privateReciprocal{c.PrivateMembershipReciprocalSnapshot{SpaceID: r.SpaceID, ActorUID: r.ActorUID, AccountContinuityID: r.AccountContinuityID, ContactID: r.ContactID, SubjectKind: r.SubjectKind, Roles: r.Roles, MembershipGeneration: r.MembershipGeneration, BindingGeneration: r.BindingGeneration, AuthorityEventID: r.AuthorityEventID, Active: true}}
	a := facade4spaceus.NewPrivateMembershipProofAuthority(facade4spaceus.PrivateMembershipProofAuthorityConfig{ContactContinuityReader: &PrivateMembership{}, ReciprocalReader: reciprocal, ForbidUserSpaceBriefs: true})
	var proof c.PrivateMembershipProof
	err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		var e error
		proof, e = a.VerifyPrivateMembershipInSession(ctx, tx, c.PrivateMembershipProofRequest{SpaceID: r.SpaceID, ActorUID: r.ActorUID, ContactID: r.ContactID, ExpectedGate: r.InviteGate, ExpectedMembershipGeneration: r.MembershipGeneration, ExpectedBindingGeneration: r.BindingGeneration, ExpectedAuthorityEventID: r.AuthorityEventID})
		return e
	})
	return proof, err
}
func TestPrivateMembershipAdmitVerifyDepartRejoin(t *testing.T) {
	db, r := privateSeed(t)
	require.NoError(t, privateApply(db, r))
	require.NoError(t, privateApply(db, r))
	proof, err := privateVerify(db, r)
	require.NoError(t, err)
	require.True(t, proof.IsVerifiedByCore())
	// Private admission must never add the child to personal indexes; serialized
	// company module is a whitelist, not a copied personal account/profile.
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		u := dbo4userus.NewUserEntry(r.ActorUID)
		m := NewContactusSpaceEntry(r.SpaceID)
		require.NoError(t, tx.GetMulti(ctx, []record.Record{u.Record, m.Record}))
		require.Empty(t, u.Data.SpaceIDs)
		require.Empty(t, u.Data.Spaces)
		b, e := json.Marshal(m.Data.Contacts[r.ContactID])
		require.NoError(t, e)
		require.NotContains(t, string(b), "accounts")
		require.NotContains(t, string(b), "email")
		require.NotContains(t, string(b), "private@example.test")
		return nil
	}))
	depart := r
	depart.Action = c.PrivateMembershipMutationDepart
	depart.Roles = nil
	depart.AuthorityEventID = "departure1"
	depart.OccurredAt = depart.OccurredAt.Add(time.Hour)
	require.NoError(t, privateApply(db, depart))
	_, err = privateVerify(db, r)
	require.Error(t, err)
	next := r
	next.MembershipGeneration = strings.Repeat("5", 32)
	next.BindingGeneration = strings.Repeat("6", 32)
	next.AuthorityEventID = "admission2"
	next.OccurredAt = next.OccurredAt.Add(2 * time.Hour)
	require.NoError(t, privateApply(db, next))
	_, err = privateVerify(db, next)
	require.NoError(t, err)
	require.ErrorIs(t, privateApply(db, depart), c.ErrPrivateMembershipStaleGeneration)
	require.ErrorIs(t, privateApply(db, r), c.ErrPrivateMembershipStaleGeneration)
	_, err = privateVerify(db, r)
	require.Error(t, err)
}
func TestPrivateMembershipFences(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*c.PrivateMembershipMutationRequest)
	}{
		{"malformed_uid", func(r *c.PrivateMembershipMutationRequest) { r.ActorUID = "invalid/path" }},
		{"parent", func(r *c.PrivateMembershipMutationRequest) { r.ParentSpaceID = "foreign_parent" }},
		{"account", func(r *c.PrivateMembershipMutationRequest) { r.AccountContinuityID = strings.Repeat("7", 32) }},
		{"gate", func(r *c.PrivateMembershipMutationRequest) { r.InviteGate = "wrong" }},
		{"reserved", func(r *c.PrivateMembershipMutationRequest) { r.Roles = []string{"member", "mentor"} }},
		{"owner", func(r *c.PrivateMembershipMutationRequest) { r.Roles = []string{"owner"} }},
		{"role_only", func(r *c.PrivateMembershipMutationRequest) {
			r.SubjectKind = c.PrivateMembershipSubjectRoleHolder
			r.Roles = []string{"mentor"}
		}},
		{"missing_event", func(r *c.PrivateMembershipMutationRequest) { r.AuthorityEventID = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) { db, r := privateSeed(t); tc.change(&r); require.Error(t, privateApply(db, r)) })
	}
}
func TestPrivateMembershipPlanAndRollback(t *testing.T) {
	db, r := privateSeed(t)
	failure := errors.New("reciprocal failure")
	require.ErrorIs(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, err := (&PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, tx, r)
		require.NoError(t, err)
		require.Error(t, p.Apply(ctx, unusedWriteTx{}))
		require.NoError(t, p.Apply(ctx, tx))
		require.NoError(t, p.Apply(ctx, tx))
		return failure
	}), failure)
	_, err := privateVerify(db, r)
	require.Error(t, err)
	require.NoError(t, privateApply(db, r))
	// A generic native authority change makes the old private continuity unusable.
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, NewContactKey(r.SpaceID, r.ContactID), []update.Update{update.ByFieldName("bindingGeneration", strings.Repeat("8", 32))})
	}))
	_, err = privateVerify(db, r)
	require.Error(t, err)
	require.ErrorIs(t, privateApply(db, r), c.ErrPrivateMembershipStaleGeneration)
}

func TestPrivateMembershipMalformedAndConflicts(t *testing.T) {
	owner := &PrivateMembership{}
	_, r := privateSeed(t)
	_, err := owner.PrepareMembershipMutationInTransaction(context.Background(), nil, r)
	require.Error(t, err)
	_, err = owner.ReadContactContinuityInSession(context.Background(), nil, r.SpaceID, r.ActorUID, r.ContactID)
	require.Error(t, err)
	for _, change := range []func(*c.PrivateMembershipMutationRequest){
		func(r *c.PrivateMembershipMutationRequest) { r.Action = "invalid" },
		func(r *c.PrivateMembershipMutationRequest) { r.AccountContinuityID = "invalid" },
		func(r *c.PrivateMembershipMutationRequest) { r.ContactID = "invalid/path" },
		func(r *c.PrivateMembershipMutationRequest) { r.MembershipGeneration = "invalid" },
		func(r *c.PrivateMembershipMutationRequest) {
			r.Action = c.PrivateMembershipMutationDepart
			r.Roles = []string{"member"}
		},
		func(r *c.PrivateMembershipMutationRequest) {
			r.Action = c.PrivateMembershipMutationDepart
			r.Roles = nil
		},
	} {
		db, r := privateSeed(t)
		change(&r)
		require.Error(t, privateApply(db, r))
	}
	db, r := privateSeed(t)
	require.NoError(t, privateApply(db, r))
	conflicting := r
	conflicting.AuthorityEventID = "other"
	require.ErrorIs(t, privateApply(db, conflicting), c.ErrPrivateMembershipStaleGeneration)
	conflicting = r
	conflicting.OccurredAt = conflicting.OccurredAt.Add(time.Second)
	require.ErrorIs(t, privateApply(db, conflicting), c.ErrPrivateMembershipStaleGeneration)
	// Returned event roles are a defensive copy, not mutable authority.
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := owner.PrepareMembershipMutationInTransaction(ctx, tx, r)
		require.NoError(t, e)
		event, e := p.VerifiedEvent()
		require.NoError(t, e)
		event.Roles[0] = "owner"
		again, e := p.VerifiedEvent()
		require.NoError(t, e)
		require.Equal(t, []string{"member"}, again.Roles)
		return nil
	}))
}

type privateFaultTx struct {
	dal.ReadwriteTransaction
	at, n   int
	failure error
}

func (t *privateFaultTx) fail() error {
	t.n++
	if t.n == t.at {
		return t.failure
	}
	return nil
}
func (t *privateFaultTx) Get(ctx context.Context, r record.Record) error {
	if e := t.fail(); e != nil {
		return e
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}
func (t *privateFaultTx) GetMulti(ctx context.Context, r []record.Record) error {
	if e := t.fail(); e != nil {
		return e
	}
	return t.ReadwriteTransaction.GetMulti(ctx, r)
}
func (t *privateFaultTx) Update(ctx context.Context, k *record.Key, u []update.Update, p ...dal.Precondition) error {
	if e := t.fail(); e != nil {
		return e
	}
	return t.ReadwriteTransaction.Update(ctx, k, u, p...)
}
func (t *privateFaultTx) Insert(ctx context.Context, r record.Record, p ...dal.InsertOption) error {
	if e := t.fail(); e != nil {
		return e
	}
	return t.ReadwriteTransaction.Insert(ctx, r, p...)
}
func (t *privateFaultTx) Set(ctx context.Context, r record.Record) error {
	if e := t.fail(); e != nil {
		return e
	}
	return t.ReadwriteTransaction.Set(ctx, r)
}

func TestPrivateMembershipStorageFailureAtomicity(t *testing.T) {
	failure := errors.New("native storage unavailable")
	// Every actual native read/write boundary, including generation claims and
	// authority-event inserts, must abort the owning transaction without leakage.
	for _, depart := range []bool{false, true} {
		for at := 1; at < 30; at++ {
			db, r := privateSeed(t)
			if depart {
				require.NoError(t, privateApply(db, r))
				r.Action = c.PrivateMembershipMutationDepart
				r.Roles = nil
				r.AuthorityEventID = "depart"
			}
			calls := 0
			err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				f := &privateFaultTx{ReadwriteTransaction: tx, at: at, failure: failure}
				p, e := (&PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, f, r)
				if e == nil {
					e = p.Apply(ctx, f)
				}
				calls = f.n
				return e
			})
			if at > calls {
				require.NoError(t, err)
				break
			}
			require.ErrorIs(t, err, failure)
			_, readErr := (&PrivateMembership{}).ReadContactContinuityInSession(context.Background(), nil, r.SpaceID, r.ActorUID, r.ContactID)
			require.Error(t, readErr)
			check := r
			if depart {
				check.Action = c.PrivateMembershipMutationAdmit
				check.Roles = []string{"member"}
				check.AuthorityEventID = "admission1"
			}
			_, verifyErr := privateVerify(db, check)
			if depart {
				require.NoError(t, verifyErr)
			} else {
				require.Error(t, verifyErr)
			}
		}
	}
}

func TestPrivateMembershipCurrentCorruptionFailsClosed(t *testing.T) {
	for _, kind := range []string{"module_duplicate", "module_wrong_contact", "module_index", "contact_binding", "personal_index", "inactive_user", "foreign_contact", "row_identity", "row_native", "immutable_event", "missing_native"} {
		t.Run(kind, func(t *testing.T) {
			db, r := privateSeed(t)
			require.NoError(t, privateApply(db, r))
			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				switch kind {
				case "module_duplicate", "module_wrong_contact", "module_index":
					m := NewContactusSpaceEntry(r.SpaceID)
					if e := tx.Get(ctx, m.Record); e != nil {
						return e
					}
					switch kind {
					case "module_duplicate":
						copy := *m.Data.Contacts[r.ContactID]
						m.Data.Contacts["duplicate"] = &copy
					case "module_wrong_contact":
						m.Data.Contacts[r.ContactID].UserID = "other"
					default:
						m.Data.UserIDs = nil
					}
					return tx.Set(ctx, m.Record)
				case "contact_binding":
					return tx.Update(ctx, NewContactKey(r.SpaceID, r.ContactID), []update.Update{update.ByFieldName("bindingGeneration", strings.Repeat("9", 32))})
				case "foreign_contact":
					return tx.Update(ctx, NewContactKey(r.SpaceID, r.ContactID), []update.Update{update.ByFieldName("userID", "other")})
				case "personal_index":
					u := dbo4userus.NewUserEntry(r.ActorUID)
					return tx.Update(ctx, u.Record.Key(), []update.Update{update.ByFieldName("spaceIDs", []string{string(r.SpaceID)})})
				case "inactive_user":
					u := dbo4userus.NewUserEntry(r.ActorUID)
					return tx.Update(ctx, u.Record.Key(), []update.Update{update.ByFieldName("status", "archived")})
				case "immutable_event":
					return tx.Update(ctx, privateMembershipEventKey(r.SpaceID, r.AuthorityEventID), []update.Update{update.ByFieldName("authorityEventID", "corrupt")})
				default:
					row := privateMembershipRow{}
					rr := record.NewRecordWithData(privateMembershipKey(r.SpaceID, r.ActorUID), &row)
					if e := tx.Get(ctx, rr); e != nil {
						return e
					}
					switch kind {
					case "row_identity":
						row.Event.ActorUID = "other"
					case "row_native":
						row.NativeEvent.SpaceID = "foreign"
					default:
						native, e := contractdal.NewAuthorityEventRecord(row.NativeEvent)
						if e != nil {
							return e
						}
						return tx.Delete(ctx, native.Key())
					}
					return tx.Set(ctx, rr)
				}
			}))
			_, err := privateVerify(db, r)
			require.Error(t, err)
		})
	}
}

func TestPrivateMembershipRoleOnlyDeclaredPolicy(t *testing.T) {
	const gate = "private_contactus_role_test"
	require.NoError(t, c.RegisterSpaceRolePolicy(c.SpaceRolePolicy{Gate: gate, ReservedSpaceIDs: []coretypes.SpaceID{"private_company_test"}, RequiredSpaceType: coretypes.SpaceTypeCompany, RequiredMarker: "private_test", ReservedRoles: []string{"mentor"}, RoleOnlyInviteRoles: []string{"mentor"}}))
	db, r := privateSeed(t)
	r.InviteGate = gate
	r.SubjectKind = c.PrivateMembershipSubjectRoleHolder
	r.Roles = []string{"mentor"}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s := dbo4spaceus.NewSpaceEntry(r.SpaceID)
		return tx.Update(ctx, s.Record.Key(), []update.Update{update.ByFieldName("inviteGate", gate)})
	}))
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, NewContactusSpaceKey(r.SpaceID), []update.Update{update.ByFieldName("privateMembershipGate", gate)})
	}))
	require.NoError(t, privateApply(db, r))
	require.NoError(t, privateApply(db, r))
	reciprocal := &privateReciprocal{c.PrivateMembershipReciprocalSnapshot{SpaceID: r.SpaceID, ActorUID: r.ActorUID, AccountContinuityID: r.AccountContinuityID, ContactID: r.ContactID, SubjectKind: r.SubjectKind, Roles: r.Roles, MembershipGeneration: r.MembershipGeneration, BindingGeneration: r.BindingGeneration, AuthorityEventID: r.AuthorityEventID, Active: true}}
	a := facade4spaceus.NewPrivateMembershipProofAuthority(facade4spaceus.PrivateMembershipProofAuthorityConfig{ContactContinuityReader: &PrivateMembership{}, ReciprocalReader: reciprocal, ForbidUserSpaceBriefs: true})
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := a.VerifyPrivateMembershipInSession(ctx, tx, c.PrivateMembershipProofRequest{SpaceID: r.SpaceID, ActorUID: r.ActorUID, ContactID: r.ContactID, SubjectKind: r.SubjectKind, RequiredRole: "mentor"})
		if e == nil {
			require.True(t, p.IsVerifiedByCore())
		}
		return e
	}))
	r.Action = c.PrivateMembershipMutationDepart
	r.Roles = nil
	r.AuthorityEventID = "role_depart"
	require.NoError(t, privateApply(db, r))
	require.NoError(t, privateApply(db, r))
}

func TestPrivateMembershipReusedOlderGenerationsRefused(t *testing.T) {
	db, r := privateSeed(t)
	require.NoError(t, privateApply(db, r))
	first := r
	for i := 0; i < 2; i++ {
		d := r
		d.Action = c.PrivateMembershipMutationDepart
		d.Roles = nil
		d.AuthorityEventID = fmt.Sprintf("depart%d", i)
		require.NoError(t, privateApply(db, d))
		r.MembershipGeneration = fmt.Sprintf("%032d", i+7)
		r.BindingGeneration = fmt.Sprintf("%032d", i+9)
		r.AuthorityEventID = fmt.Sprintf("admit%d", i+2)
		require.NoError(t, privateApply(db, r))
	}
	d := r
	d.Action = c.PrivateMembershipMutationDepart
	d.Roles = nil
	d.AuthorityEventID = "depart_final"
	require.NoError(t, privateApply(db, d))
	first.AuthorityEventID = "reused_generation"
	require.ErrorIs(t, privateApply(db, first), c.ErrPrivateMembershipStaleGeneration)
}

func TestPrivateMembershipAdmissionRecordRefusals(t *testing.T) {
	for _, kind := range []string{"missing_contact", "personal_index", "invalid_user", "unmarked", "wrong_marker", "foreign_contact", "foreign_brief", "duplicate_uid", "inactive_contact", "location"} {
		t.Run(kind, func(t *testing.T) {
			db, r := privateSeed(t)
			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				switch kind {
				case "missing_contact":
					return tx.Delete(ctx, NewContactKey(r.SpaceID, r.ContactID))
				case "personal_index":
					u := dbo4userus.NewUserEntry(r.ActorUID)
					space := dbo4spaceus.NewSpaceEntry(r.SpaceID)
					if err := tx.GetMulti(ctx, []record.Record{u.Record, space.Record}); err != nil {
						return err
					}
					u.Data.SetSpaceBrief(r.SpaceID, &dbo4userus.UserSpaceBrief{SpaceBrief: space.Data.SpaceBrief, UserContactID: r.ContactID, Roles: []string{"member"}})
					if err := u.Data.Validate(); err != nil {
						return err
					}
					return tx.Set(ctx, u.Record)
				case "invalid_user":
					u := dbo4userus.NewUserEntry(r.ActorUID)
					return tx.Update(ctx, u.Record.Key(), []update.Update{update.ByFieldName("status", "invalid")})
				case "unmarked", "wrong_marker":
					marker := ""
					if kind == "wrong_marker" {
						marker = "foreign"
					}
					return tx.Update(ctx, NewContactusSpaceKey(r.SpaceID), []update.Update{update.ByFieldName("privateMembershipGate", marker)})
				case "foreign_contact":
					return tx.Update(ctx, NewContactKey(r.SpaceID, r.ContactID), []update.Update{update.ByFieldName("userID", "other")})
				case "inactive_contact":
					return tx.Update(ctx, NewContactKey(r.SpaceID, r.ContactID), []update.Update{update.ByFieldName("status", "archived")})
				case "location":
					return tx.Update(ctx, NewContactKey(r.SpaceID, r.ContactID), []update.Update{update.ByFieldName("type", "location"), update.ByFieldName("parentID", "location_parent")})
				default:
					m := NewContactusSpaceEntry(r.SpaceID)
					if err := tx.Get(ctx, m.Record); err != nil {
						return err
					}
					if kind == "foreign_brief" {
						m.Data.Contacts[r.ContactID].UserID = "other"
					} else {
						b := *m.Data.Contacts[r.ContactID]
						b.UserID = r.ActorUID
						m.Data.Contacts["duplicate"] = &b
					}
					return tx.Set(ctx, m.Record)
				}
			}))
			require.Error(t, privateApply(db, r))
		})
	}
	db, r := privateSeed(t)
	r.Roles = nil
	require.Error(t, privateApply(db, r))
}

func TestPrivateMembershipReaderStorageAndImmutableRefusals(t *testing.T) {
	for at := 1; at <= 4; at++ {
		db, r := privateSeed(t)
		require.NoError(t, privateApply(db, r))
		failure := errors.New("read unavailable")
		require.ErrorIs(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_, e := (&PrivateMembership{}).ReadContactContinuityInSession(ctx, &privateFaultTx{ReadwriteTransaction: tx, at: at, failure: failure}, r.SpaceID, r.ActorUID, r.ContactID)
			return e
		}), failure)
	}
	for _, kind := range []string{"invalid_native_epoch", "native_payload", "invalid_row_event", "row_generation"} {
		t.Run(kind, func(t *testing.T) {
			db, r := privateSeed(t)
			require.NoError(t, privateApply(db, r))
			require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				row := privateMembershipRow{}
				rr := record.NewRecordWithData(privateMembershipKey(r.SpaceID, r.ActorUID), &row)
				if e := tx.Get(ctx, rr); e != nil {
					return e
				}
				switch kind {
				case "invalid_native_epoch":
					row.NativeEvent.MembershipGeneration = "invalid"
				case "invalid_row_event":
					row.Event.ContactID = ""
				case "row_generation":
					row.NativeEvent.MembershipGeneration = strings.Repeat("9", 32)
				default:
					native, e := contractdal.NewAuthorityEventRecord(row.NativeEvent)
					if e != nil {
						return e
					}
					return tx.Update(ctx, native.Key(), []update.Update{update.ByFieldName("observedAt", time.Now().UTC())})
				}
				return tx.Set(ctx, rr)
			}))
			_, e := privateVerify(db, r)
			require.Error(t, e)
			// A corrupt owning row also cannot be adopted by a later mutation.
			r.AuthorityEventID = "fresh_after_corruption"
			require.Error(t, privateApply(db, r))
		})
	}
	var nilTx *privateFaultTx
	require.False(t, validPrivateMembershipTx(nilTx))
	require.False(t, validPrivateMembershipTx(privateCoordinatorTx{}))
}

func (t *privateFaultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if e := t.fail(); e != nil {
		return nil, e
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}

type privateCoordinatorTx struct{ dal.ReadTransaction }

func (privateCoordinatorTx) RunReadonlyTransaction(context.Context, dal.ROTxWorker, ...dal.TransactionOption) error {
	panic("must reject coordinator, not start transaction")
}

func TestPrivateMembershipHiddenDuplicateContactRefused(t *testing.T) {
	db, r := privateSeed(t)
	require.NoError(t, privateApply(db, r))
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		original := NewContactEntry(r.SpaceID, r.ContactID)
		if err := tx.Get(ctx, original.Record); err != nil {
			return err
		}
		copy := *original.Data
		hidden := NewContactEntryWithData(r.SpaceID, "hidden_duplicate", &copy)
		return tx.Insert(ctx, hidden.Record)
	}))
	// The corrupt document is deliberately absent from the module map: native
	// discovery must still detect it, rather than trusting a stale projection.
	_, err := privateVerify(db, r)
	require.Error(t, err)
	require.ErrorIs(t, privateApply(db, r), c.ErrPrivateMembershipAmbiguous)
}
