package facade4contactus

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-core-modules/auth/accountguard"
	"github.com/sneat-co/sneat-core-modules/auth/contract4authority"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	contractdal "github.com/sneat-co/sneat-ext-contracts/contactus/dal4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/with"
)

const producerParent coretypes.SpaceID = "producer_company"
const producerUID = "producer_system_uid"
const producerPeer = "producer_peer_uid"
const producerGate = "commitius.group_join"
const producerParentGate = "commitius.staff"
const producerMarker = "t06producer-native-marker"
const producerRole = "producer_system"
const producerOperation = "producer_group_operation"

// The trusted composition fixture delegates CURRENT principal verification to
// actual published Core and durable canonical parent/contact/claim records.
// This is not delivery of CM's T04 bootstrap or authorization HTTP journey.
type producerPrincipal struct{}

func (producerPrincipal) AuthorityID() string { return producerUID }
func (producerPrincipal) Gate() string        { return producerParentGate }
func (producerPrincipal) Marker() string      { return producerMarker }
func (producerPrincipal) VerifyCurrent(ctx context.Context, tx dal.ReadSession) error {
	return facade4spaceus.VerifySystemPrincipalInTransaction(ctx, tx, c.VerifySystemPrincipalParams{SpaceID: producerParent, ContactID: "system", ExpectedUserID: producerUID, Gate: producerParentGate, RequiredRole: producerRole, ExpectedMembershipGeneration: strings.Repeat("5", 32), ExpectedBindingGeneration: strings.Repeat("6", 32)})
}

// Explicit allocation participant double for package-local default coverage.
// A contactusext integration test separately uses the real registered builder.
type producerContributorDouble struct{}

func (producerContributorDouble) BuildSpaceCreationRecords(spaceID coretypes.SpaceID, id string, brief briefs4contactus.ContactBrief, now time.Time, actor string) ([]record.Record, error) {
	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	module.Data.AddContact(id, &brief)
	module.Data.AddUserID(brief.UserID)
	contact := dal4contactus.NewContactEntry(spaceID, id)
	contact.Data.ContactBrief = brief
	contact.Data.Status = dbmodels.StatusActive
	contact.Data.CreatedAt = now
	contact.Data.CreatedBy = actor
	contact.Data.IncreaseVersion(now, actor)
	contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	contact.Data.RotateAuthorityGenerations()
	event, e := contractdal.NewAuthorityEventRecord(contract4contactus.ContactAuthorityEvent{V: 1, SpaceID: string(spaceID), ContactID: id, UserID: brief.UserID, MembershipGeneration: contact.Data.MembershipGeneration, BindingGeneration: contact.Data.BindingGeneration, Status: "active", Member: true, ObservedAt: now})
	if e != nil {
		return nil, e
	}
	return []record.Record{module.Record, contact.Record, event}, nil
}
func producerUser(uid, title string) dbo4userus.UserEntry {
	u := dbo4userus.NewUserEntry(uid)
	u.Data.Type = briefs4contactus.ContactTypePerson
	u.Data.Title = title
	u.Data.Status = dbmodels.StatusActive
	u.Data.Gender = dbmodels.GenderUnknown
	u.Data.AgeGroup = dbmodels.AgeGroupAdult
	u.Data.CountryID = with.UnknownCountryID
	u.Data.AccountContinuityID = strings.Repeat("9", 32)
	u.Data.Created.Client = dbmodels.RemoteClientInfo{HostOrApp: "producer-test", RemoteAddr: "127.0.0.1"}
	return u
}
func producerContext(db dal.DB, operation string) facade.ContextWithUser {
	principal := producerPrincipal{}
	owner := c.TrustedGateOwner{GateValue: producerGate, ModuleValue: "commitius", CreatorUserIDValue: producerUID, OperationIDValue: operation, ParentSpaceIDValue: string(producerParent), SystemCreator: true, Validator: principal.VerifyCurrent}
	ctx := contract4authority.WithTrustedPrincipal(facade.WithSneatDB(context.Background(), db), principal)
	ctx = c.WithGateOwner(ctx, owner)
	ctx = c.WithOptedInGate(ctx, producerParentGate, c.GatedWriteAuthorizerFunc(func(ctx context.Context, tx dal.ReadSession, p c.GatedWriteParams) error {
		childOwner, ok := c.GateOwnerFromContext(ctx)
		if !ok || childOwner.Gate() != producerGate || p.Gate != producerParentGate || p.Action != c.WriteActionCreateChildSpace || p.SpaceID != producerParent || p.ActorUserID != producerUID || p.TargetUserID != producerUID {
			return c.ErrGatedWriteDenied
		}
		return principal.VerifyCurrent(ctx, tx)
	}))
	return facade.NewContextWithUserID(ctx, producerUID)
}
func producerFixture(t *testing.T) (facade.ContextWithUser, dal.DB) {
	t.Helper()
	facade4spaceus.RegisterContactusSpaceContributor(producerContributorDouble{})
	require.NoError(t, c.RegisterSpaceRolePolicy(c.SpaceRolePolicy{Gate: producerParentGate, ReservedSpaceIDs: []coretypes.SpaceID{producerParent}, RequiredSpaceType: coretypes.SpaceTypeCompany, RequiredMarker: producerMarker, ReservedRoles: []string{producerRole}}))
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now().UTC().Truncate(time.Microsecond)
	parent := dbo4spaceus.NewSpaceEntry(producerParent)
	parent.Data.Type = coretypes.SpaceTypeCompany
	parent.Data.Title = "Producer company fixture"
	parent.Data.Status = dbmodels.StatusActive
	parent.Data.CreatedAt = now
	parent.Data.CreatedBy = producerUID
	parent.Data.IncreaseVersion(now, producerUID)
	parent.Data.UserIDs = []string{producerUID}
	parent.Data.InviteGate = producerParentGate
	parent.Data.BootstrapMarker = producerMarker
	parent.Data.LifecycleEpoch = strings.Repeat("3", 32)
	parent.Data.LineageID = strings.Repeat("4", 32)
	require.NoError(t, parent.Data.Validate())
	creator := producerUser(producerUID, "Native system creator")
	creator.Data.BootstrapMarker = producerMarker
	creator.Data.Accounts = []string{"email:system-private@example.test"}
	require.NoError(t, creator.Data.Validate())
	peer := producerUser(producerPeer, "Peer display name")
	peer.Data.Accounts = []string{"email:peer-private@example.test"}
	require.NoError(t, peer.Data.Validate())
	system := dal4contactus.NewContactEntry(producerParent, "system")
	system.Data.Type = briefs4contactus.ContactTypePerson
	system.Data.Title = "Native creator"
	system.Data.Gender = dbmodels.GenderUnknown
	system.Data.AgeGroup = dbmodels.AgeGroupUnknown
	system.Data.Status = dbmodels.StatusActive
	system.Data.UserID = producerUID
	system.Data.Roles = []string{"member", producerRole}
	system.Data.MembershipGeneration = strings.Repeat("5", 32)
	system.Data.BindingGeneration = strings.Repeat("6", 32)
	system.Data.CreatedAt = now
	system.Data.CreatedBy = producerUID
	system.Data.IncreaseVersion(now, producerUID)
	system.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	require.NoError(t, system.Data.Validate())
	module := dal4contactus.NewContactusSpaceEntry(producerParent)
	module.Data.AddContact("system", &system.Data.ContactBrief)
	module.Data.AddUserID(producerUID)
	claim := contract4authority.ReservedPrincipalClaim{Version: 1, UID: producerUID, SpaceID: string(producerParent), Gate: producerParentGate, Marker: producerMarker, ContactID: "system", Role: producerRole, Roles: []string{producerRole}, MembershipGeneration: system.Data.MembershipGeneration, BindingGeneration: system.Data.BindingGeneration}
	registration := struct {
		Version int    `json:"version" firestore:"version"`
		Gate    string `json:"gate" firestore:"gate"`
		Marker  string `json:"marker" firestore:"marker"`
	}{1, producerParentGate, producerMarker}
	require.NoError(t, db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, []record.Record{parent.Record, creator.Record, peer.Record, system.Record, module.Record, record.NewRecordWithData(contract4authority.ReservedPrincipalClaimKey(producerUID), &claim), record.NewRecordWithData(contract4authority.PrincipalClaimKey(producerUID), &registration)})
	}))
	return producerContext(db, producerOperation), db
}
func producerRequest() PrivateGroupRequest {
	return PrivateGroupRequest{RequestID: producerOperation, Title: "Private peer group"}
}
func producerStored(t *testing.T, ctx context.Context, db dal.DB, group PrivateGroupIdentity, contact string) string {
	t.Helper()
	space := dbo4spaceus.NewSpaceEntry(group.SpaceID)
	module := dal4contactus.NewContactusSpaceEntry(group.SpaceID)
	user := dbo4userus.NewUserEntry(producerPeer)
	records := []record.Record{space.Record, module.Record, user.Record}
	var person *dbo4contactus.ContactDbo
	if contact != "" {
		entry := dal4contactus.NewContactEntry(group.SpaceID, contact)
		records = append(records, entry.Record)
		person = entry.Data
	}
	require.NoError(t, db.GetMulti(ctx, records))
	raw, e := json.Marshal([]any{space.Data, module.Data, user.Data, person})
	require.NoError(t, e)
	return string(raw)
}

func TestPrivateGroupProducerCreatesBeforeExposureAndPreparesUnboundContact(t *testing.T) {
	ctx, db := producerFixture(t)
	group, err := EnsurePrivateGroup(ctx, producerRequest())
	require.NoError(t, err)
	require.NotEmpty(t, group.SpaceID)
	require.NoError(t, dbo4spaceus.ValidateSpaceLineageID(group.LineageID))
	require.Equal(t, producerParent, group.ParentSpaceID)
	require.Equal(t, producerGate, group.Gate)
	require.Equal(t, producerUID, group.CreatorUID)
	require.Zero(t, group.CreatedAtUTC.Nanosecond()%1000)
	replay, err := EnsurePrivateGroup(ctx, producerRequest())
	require.NoError(t, err)
	require.Equal(t, group, replay)
	module := dal4contactus.NewContactusSpaceEntry(group.SpaceID)
	space := dbo4spaceus.NewSpaceEntry(group.SpaceID)
	creator := dbo4userus.NewUserEntry(producerUID)
	require.NoError(t, db.GetMulti(ctx, []record.Record{module.Record, space.Record, creator.Record}))
	require.Equal(t, producerGate, module.Data.PrivateMembershipGate)
	require.Equal(t, coretypes.SpaceTypeTeam, space.Data.Type)
	require.Empty(t, creator.Data.SpaceIDs)
	require.Empty(t, creator.Data.Spaces)
	raw, err := json.Marshal(module.Data)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "system-private@example.test")
	contact, err := EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.NoError(t, err)
	require.NotEmpty(t, contact.ContactID)
	require.Equal(t, strings.Repeat("9", 32), contact.AccountContinuityID)
	before := producerStored(t, ctx, db, group, contact.ContactID)
	same, err := EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.NoError(t, err)
	require.Equal(t, contact, same)
	require.Equal(t, before, producerStored(t, ctx, db, group, contact.ContactID))
	person := dal4contactus.NewContactEntry(group.SpaceID, contact.ContactID)
	peer := dbo4userus.NewUserEntry(producerPeer)
	require.NoError(t, db.GetMulti(ctx, []record.Record{person.Record, module.Record, space.Record, peer.Record}))
	require.Empty(t, person.Data.UserID)
	require.Empty(t, person.Data.Roles)
	require.False(t, person.Data.Joined)
	require.Empty(t, person.Data.Accounts)
	require.Empty(t, peer.Data.SpaceIDs)
	require.Empty(t, peer.Data.Spaces)
	require.NotContains(t, space.Data.UserIDs, producerPeer)
	require.NotContains(t, module.Data.UserIDs, producerPeer)
	require.False(t, module.Data.Contacts[contact.ContactID].Joined)
	raw, err = json.Marshal(module.Data)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "peer-private@example.test")
	// The prepared identity is usable by the unchanged actual native admission.
	request := c.PrivateMembershipMutationRequest{Action: c.PrivateMembershipMutationAdmit, SpaceID: group.SpaceID, ParentSpaceID: group.ParentSpaceID, InviteGate: group.Gate, ActorUID: producerPeer, AccountContinuityID: contact.AccountContinuityID, ContactID: contact.ContactID, SubjectKind: c.PrivateMembershipSubjectMember, Roles: []string{"member"}, MembershipGeneration: strings.Repeat("a", 32), BindingGeneration: strings.Repeat("b", 32), AuthorityEventID: "producer_admission", OccurredAt: time.Now().UTC()}
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, e := (&dal4contactus.PrivateMembership{}).PrepareMembershipMutationInTransaction(ctx, tx, request)
		if e != nil {
			return e
		}
		return p.Apply(ctx, tx)
	}))
	same, err = EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.NoError(t, err)
	require.Equal(t, contact, same)
	reciprocal := mutationReciprocal{c.PrivateMembershipReciprocalSnapshot{SpaceID: group.SpaceID, ParentSpaceID: group.ParentSpaceID, ActorUID: producerPeer, AccountContinuityID: contact.AccountContinuityID, ContactID: contact.ContactID, SubjectKind: request.SubjectKind, Roles: request.Roles, MembershipGeneration: request.MembershipGeneration, BindingGeneration: request.BindingGeneration, AuthorityEventID: request.AuthorityEventID, Active: true}}
	authority := facade4spaceus.NewPrivateMembershipProofAuthority(facade4spaceus.PrivateMembershipProofAuthorityConfig{ContactContinuityReader: &dal4contactus.PrivateMembership{}, ReciprocalReader: reciprocal, ForbidUserSpaceBriefs: true})
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		proof, e := authority.VerifyPrivateMembershipInSession(ctx, tx, c.PrivateMembershipProofRequest{SpaceID: group.SpaceID, ExpectedParentSpaceID: group.ParentSpaceID, ExpectedGate: group.Gate, ActorUID: producerPeer, ContactID: contact.ContactID})
		if e == nil {
			require.True(t, proof.IsVerifiedByCore())
		}
		return e
	}))
}

func TestPrivateGroupProducerAuthorityReplayAndScopeRefusals(t *testing.T) {
	ctx, db := producerFixture(t)
	group, err := EnsurePrivateGroup(ctx, producerRequest())
	require.NoError(t, err)
	_, err = EnsurePrivateGroup(nil, producerRequest())
	require.Error(t, err)
	_, err = EnsurePrivateGroup(userCtx(facade.WithSneatDB(context.Background(), db), producerPeer), producerRequest())
	require.Error(t, err)
	changed := producerRequest()
	changed.Title = "Different"
	_, err = EnsurePrivateGroup(ctx, changed)
	require.Error(t, err)
	changed = producerRequest()
	changed.RequestID = "other"
	_, err = EnsurePrivateGroup(ctx, changed)
	require.Error(t, err)
	wrong := group
	wrong.LineageID = strings.Repeat("7", 32)
	_, err = EnsurePrivateGroupContact(ctx, wrong, producerPeer)
	require.Error(t, err)
	_, err = EnsurePrivateGroupContact(producerContext(db, "wrong_operation"), group, producerPeer)
	require.Error(t, err)
	_, err = EnsurePrivateGroupContact(ctx, group, "bad/uid")
	require.Error(t, err)
	_, err = EnsurePrivateGroupContact(ctx, group, producerUID)
	require.Error(t, err)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, dal4contactus.NewContactKey(producerParent, "system"), []update.Update{update.ByFieldName("roles", []string{"member"})})
	}))
	_, err = EnsurePrivateGroup(ctx, producerRequest())
	require.Error(t, err)
	_, err = EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.Error(t, err)
}

type producerFaultDB struct {
	dal.DB
	at      int
	calls   int
	abort   bool
	failure error
}
type producerFaultTx struct {
	dal.ReadwriteTransaction
	owner *producerFaultDB
}

func (f *producerFaultTx) fail() error {
	f.owner.calls++
	if f.owner.calls == f.owner.at {
		return f.owner.failure
	}
	return nil
}
func (f *producerFaultTx) Get(ctx context.Context, r record.Record) error {
	if e := f.fail(); e != nil {
		return e
	}
	return f.ReadwriteTransaction.Get(ctx, r)
}
func (f *producerFaultTx) GetMulti(ctx context.Context, rows []record.Record) error {
	if e := f.fail(); e != nil {
		return e
	}
	return f.ReadwriteTransaction.GetMulti(ctx, rows)
}
func (f *producerFaultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if e := f.fail(); e != nil {
		return nil, e
	}
	return f.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}
func (f *producerFaultTx) Insert(ctx context.Context, r record.Record, o ...dal.InsertOption) error {
	if e := f.fail(); e != nil {
		return e
	}
	return f.ReadwriteTransaction.Insert(ctx, r, o...)
}
func (f *producerFaultTx) InsertMulti(ctx context.Context, r []record.Record, o ...dal.InsertOption) error {
	if e := f.fail(); e != nil {
		return e
	}
	return f.ReadwriteTransaction.InsertMulti(ctx, r, o...)
}
func (f *producerFaultTx) Update(ctx context.Context, k *record.Key, u []update.Update, o ...dal.Precondition) error {
	if e := f.fail(); e != nil {
		return e
	}
	return f.ReadwriteTransaction.Update(ctx, k, u, o...)
}
func (f *producerFaultDB) RunReadwriteTransaction(ctx context.Context, w dal.RWTxWorker, o ...dal.TransactionOption) error {
	f.calls = 0
	return f.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if e := w(ctx, &producerFaultTx{ReadwriteTransaction: tx, owner: f}); e != nil {
			return e
		}
		if f.abort {
			return f.failure
		}
		return nil
	}, o...)
}
func TestPrivateGroupProducerStorageBoundariesRollback(t *testing.T) {
	failure := errors.New("controlled owning transaction/storage failure")
	for _, contactPhase := range []bool{false, true} {
		for at := 1; at < 120; at++ {
			ctx, db := producerFixture(t)
			var group PrivateGroupIdentity
			if contactPhase {
				var e error
				group, e = EnsurePrivateGroup(ctx, producerRequest())
				require.NoError(t, e)
			}
			fault := &producerFaultDB{DB: db, at: at, failure: failure}
			fctx := producerContext(fault, producerOperation)
			var err error
			if contactPhase {
				_, err = EnsurePrivateGroupContact(fctx, group, producerPeer)
			} else {
				_, err = EnsurePrivateGroup(fctx, producerRequest())
			}
			if at > fault.calls {
				require.NoError(t, err)
				break
			}
			require.Error(t, err)
			// Reconstruction through the public producer must work after every failure;
			// a leaked contact/identity/claim or unmarked child would refuse this retry.
			if !contactPhase {
				group, err = EnsurePrivateGroup(ctx, producerRequest())
				require.NoError(t, err)
			}
			prepared, e := EnsurePrivateGroupContact(ctx, group, producerPeer)
			require.NoError(t, e)
			require.NotEmpty(t, prepared.ContactID)
			if at == 119 {
				t.Fatal("unexpected unbounded producer storage operations")
			}
		}
	}
	for _, contactPhase := range []bool{false, true} {
		ctx, db := producerFixture(t)
		var group PrivateGroupIdentity
		if contactPhase {
			var e error
			group, e = EnsurePrivateGroup(ctx, producerRequest())
			require.NoError(t, e)
		}
		fault := &producerFaultDB{DB: db, at: 10000, abort: true, failure: failure}
		if contactPhase {
			_, e := EnsurePrivateGroupContact(producerContext(fault, producerOperation), group, producerPeer)
			require.ErrorIs(t, e, failure)
		} else {
			_, e := EnsurePrivateGroup(producerContext(fault, producerOperation), producerRequest())
			require.ErrorIs(t, e, failure)
		}
		if !contactPhase {
			var e error
			group, e = EnsurePrivateGroup(ctx, producerRequest())
			require.NoError(t, e)
		}
		_, e := EnsurePrivateGroupContact(ctx, group, producerPeer)
		require.NoError(t, e)
	}
}

func TestPrivateGroupProducerUnmarkedAndCorruptPreparationRefusals(t *testing.T) {
	for _, kind := range []string{"unmarked", "account-incarnation", "archived", "foreign-preparation", "contact-squatter", "active-index", "missing-contact", "personal-global-index", "personal-brief"} {
		t.Run(kind, func(t *testing.T) {
			ctx, db := producerFixture(t)
			group, e := EnsurePrivateGroup(ctx, producerRequest())
			require.NoError(t, e)
			contactID, key := privateGroupContactIdentity(group.SpaceID, producerPeer)
			if kind == "missing-contact" || kind == "foreign-preparation" {
				_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
				require.NoError(t, e)
			}
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				switch kind {
				case "unmarked":
					return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(group.SpaceID), []update.Update{update.ByFieldName("privateMembershipGate", "")})
				case "archived":
					return tx.Update(ctx, dbo4spaceus.NewSpaceEntry(group.SpaceID).Record.Key(), []update.Update{update.ByFieldName("status", "archived")})
				case "account-incarnation":
					return tx.Update(ctx, dbo4userus.NewUserEntry(producerPeer).Record.Key(), []update.Update{update.ByFieldName("accountContinuityId", "")})
				case "foreign-preparation":
					return tx.Update(ctx, key, []update.Update{update.ByFieldName("uid", "other")})
				case "missing-contact":
					return tx.Delete(ctx, dal4contactus.NewContactKey(group.SpaceID, contactID))
				case "active-index":
					return tx.Update(ctx, dbo4spaceus.NewSpaceEntry(group.SpaceID).Record.Key(), []update.Update{update.ByFieldName("userIDs", []string{producerUID, producerPeer})})
				case "personal-global-index":
					u := dbo4userus.NewUserEntry(producerPeer)
					space := dbo4spaceus.NewSpaceEntry(group.SpaceID)
					if e := tx.GetMulti(ctx, []record.Record{u.Record, space.Record}); e != nil {
						return e
					}
					u.Data.SetSpaceBrief(group.SpaceID, &dbo4userus.UserSpaceBrief{SpaceBrief: space.Data.SpaceBrief, UserContactID: contactID, Roles: []string{"member"}})
					return tx.Set(ctx, u.Record)
				case "personal-brief":
					return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(group.SpaceID), []update.Update{update.ByFieldPath([]string{"contacts", "private_squatter", "type"}, "person"), update.ByFieldPath([]string{"contacts", "private_squatter", "title"}, "Unsafe"), update.ByFieldPath([]string{"contacts", "private_squatter", "accounts"}, []string{"email:private@example.test"})})
				default:
					person := dal4contactus.NewContactEntry(group.SpaceID, contactID)
					person.Data.Type = briefs4contactus.ContactTypePerson
					person.Data.Title = "Unowned"
					person.Data.Gender = dbmodels.GenderUnknown
					person.Data.AgeGroup = dbmodels.AgeGroupUnknown
					person.Data.Status = dbmodels.StatusActive
					person.Data.CreatedAt = time.Now()
					person.Data.CreatedBy = producerUID
					person.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
					person.Data.IncreaseVersion(time.Now(), producerUID)
					return tx.Insert(ctx, person.Record)
				}
			}))
			_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
			require.Error(t, e)
			if kind == "unmarked" {
				_, e = EnsurePrivateGroup(ctx, producerRequest())
				require.Error(t, e)
			}
		})
	}
}

// Corrupt owning prerequisites must refuse both initial creation and replay,
// without manufacturing a partially marked child that a retry could adopt.
func TestPrivateGroupProducerPrerequisiteRefusals(t *testing.T) {
	for _, kind := range []string{"parent-archived", "creator-merged", "creator-personal-index", "hidden-duplicate", "brief-duplicate", "unbound-index", "brief-diverged"} {
		t.Run(kind, func(t *testing.T) {
			ctx, db := producerFixture(t)
			group, e := EnsurePrivateGroup(ctx, producerRequest())
			require.NoError(t, e)
			contactID, _ := privateGroupContactIdentity(group.SpaceID, producerPeer)
			if kind == "unbound-index" || kind == "brief-diverged" {
				_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
				require.NoError(t, e)
			}
			require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				switch kind {
				case "parent-archived":
					return tx.Update(ctx, dbo4spaceus.NewSpaceEntry(producerParent).Record.Key(), []update.Update{update.ByFieldName("status", "archived")})
				case "creator-merged":
					return tx.Update(ctx, dbo4userus.NewUserEntry(producerUID).Record.Key(), []update.Update{update.ByFieldName("mergedIntoUserID", "other")})
				case "creator-personal-index":
					return tx.Update(ctx, dbo4userus.NewUserEntry(producerUID).Record.Key(), []update.Update{update.ByFieldName("spaceIDs", []string{string(group.SpaceID)})})
				case "brief-duplicate":
					return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(group.SpaceID), []update.Update{update.ByFieldPath([]string{"contacts", "duplicate"}, &briefs4contactus.ContactBrief{Type: "person", Title: "Duplicate", WithUserID: dbmodels.WithUserID{UserID: producerPeer}})})
				case "unbound-index":
					return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(group.SpaceID), []update.Update{update.ByFieldName("userIDs", []string{producerUID, producerPeer})})
				case "brief-diverged":
					return tx.Update(ctx, dal4contactus.NewContactusSpaceKey(group.SpaceID), []update.Update{update.ByFieldPath([]string{"contacts", contactID, "joined"}, true)})
				default:
					duplicate := dal4contactus.NewContactEntry(group.SpaceID, "duplicate")
					duplicate.Data.UserID = producerPeer
					duplicate.Data.Type = "person"
					duplicate.Data.Title = "Duplicate"
					duplicate.Data.Gender = dbmodels.GenderUnknown
					duplicate.Data.AgeGroup = dbmodels.AgeGroupUnknown
					duplicate.Data.Status = dbmodels.StatusActive
					duplicate.Data.CreatedAt = time.Now()
					duplicate.Data.CreatedBy = producerUID
					duplicate.Data.IncreaseVersion(time.Now(), producerUID)
					duplicate.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
					return tx.Insert(ctx, duplicate.Record)
				}
			}))
			_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
			require.Error(t, e)
			if kind == "creator-personal-index" {
				_, e = EnsurePrivateGroup(ctx, producerRequest())
				require.Error(t, e)
			}
		})
	}
	ctx, db := producerFixture(t)
	_, e := EnsurePrivateGroupContact(nil, PrivateGroupIdentity{}, producerPeer)
	require.Error(t, e)
	bad := producerRequest()
	bad.Title = ""
	_, e = EnsurePrivateGroup(ctx, bad)
	require.Error(t, e)
	// A valid trusted principal with no DB cannot silently fall back to another store.
	owner, _ := c.GateOwnerFromContext(ctx)
	noDB := facade.NewContextWithUserID(facade.WithSneatDBProvider(c.WithGateOwner(contract4authority.WithTrustedPrincipal(context.Background(), producerPrincipal{}), owner), func(context.Context) (dal.DB, error) { return nil, errors.New("controlled DB unavailable") }), producerUID)
	_, e = EnsurePrivateGroup(noDB, producerRequest())
	require.Error(t, e)
	_, e = EnsurePrivateGroupContact(noDB, PrivateGroupIdentity{SpaceID: "missing"}, producerPeer)
	require.Error(t, e)
	missingPrincipal := facade.NewContextWithUserID(c.WithGateOwner(facade.WithSneatDB(context.Background(), db), owner), producerUID)
	_, e = EnsurePrivateGroup(missingPrincipal, producerRequest())
	require.Error(t, e)
	wrongOwner := c.TrustedGateOwner{GateValue: producerGate, ModuleValue: "foreignmodule", CreatorUserIDValue: producerUID, OperationIDValue: producerOperation, ParentSpaceIDValue: string(producerParent), SystemCreator: true}
	wrongModule := facade.NewContextWithUserID(c.WithGateOwner(ctx, wrongOwner), producerUID)
	_, e = EnsurePrivateGroup(wrongModule, producerRequest())
	require.Error(t, e)
}

// The external-login reserved UID policy must prevent a human-target reservation,
// but cannot disable its own already verified in-process native system creator.
var producerReservedPolicy, producerReservedPolicyError = sneatauth.NewReservedExternalUIDPolicy([]string{producerUID})

func TestPrivateGroupProducerReservedExternalUIDIsNotNativeAuthority(t *testing.T) {
	require.NoError(t, producerReservedPolicyError)
	require.NoError(t, accountguard.InstallPolicy(producerReservedPolicy))
	ctx, _ := producerFixture(t)
	group, e := EnsurePrivateGroup(ctx, producerRequest())
	require.NoError(t, e)
	_, e = EnsurePrivateGroupContact(ctx, group, producerUID)
	require.ErrorIs(t, e, sneatauth.ErrReservedExternalUID)
	_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.NoError(t, e)
}

// A registered creation participant is an owning contract, not permission to
// insert malformed or unsanitized Contactus records into a private group.
type malformedProducerContributor struct{ kind string }

func (m malformedProducerContributor) BuildSpaceCreationRecords(spaceID coretypes.SpaceID, id string, brief briefs4contactus.ContactBrief, now time.Time, actor string) ([]record.Record, error) {
	rows, e := (producerContributorDouble{}).BuildSpaceCreationRecords(spaceID, id, brief, now, actor)
	if e != nil {
		return nil, e
	}
	switch m.kind {
	case "missing-module":
		return rows[1:], nil
	case "missing-contact":
		return []record.Record{rows[0], rows[2]}, nil
	case "foreign-key":
		module := rows[0].Data().(*dbo4contactus.ContactusSpaceDbo)
		module.Contacts = map[string]*briefs4contactus.ContactBrief{"foreign": &brief}
	case "extra-person":
		module := rows[0].Data().(*dbo4contactus.ContactusSpaceDbo)
		module.AddContact("foreign", &brief)
	case "invalid-contact":
		rows[1].Data().(*dbo4contactus.ContactDbo).CreatedAt = time.Time{}
	}
	return rows, nil
}
func TestPrivateGroupProducerMalformedContributorRollback(t *testing.T) {
	for _, kind := range []string{"missing-module", "missing-contact", "foreign-key", "extra-person", "invalid-contact"} {
		t.Run(kind, func(t *testing.T) {
			ctx, _ := producerFixture(t)
			facade4spaceus.RegisterContactusSpaceContributor(malformedProducerContributor{kind})
			_, e := EnsurePrivateGroup(ctx, producerRequest())
			require.Error(t, e)
			facade4spaceus.RegisterContactusSpaceContributor(producerContributorDouble{})
			group, e := EnsurePrivateGroup(ctx, producerRequest())
			require.NoError(t, e)
			_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
			require.NoError(t, e)
			require.NotEmpty(t, group.SpaceID)
		})
	}
}

// Real differing-gate producer requests must be authorized by current native
// staff ownership and an explicit child policy, not by a chosen gate string.
func TestPrivateGroupProducerDistinctGateRefusals(t *testing.T) {
	for _, kind := range []string{"foreign-module-gate", "wrong-owned-child-gate", "wrong-parent", "absent-policy", "nil-policy"} {
		t.Run(kind, func(t *testing.T) {
			allowed, db := producerFixture(t)
			original, _ := c.GateOwnerFromContext(allowed)
			principal := producerPrincipal{}
			owner := c.TrustedGateOwner{GateValue: producerGate, ModuleValue: "commitius", CreatorUserIDValue: producerUID, OperationIDValue: producerOperation, ParentSpaceIDValue: string(producerParent), SystemCreator: true, Validator: principal.VerifyCurrent}
			switch kind {
			case "foreign-module-gate":
				owner.GateValue = "foreign.group_join"
			case "wrong-owned-child-gate":
				owner.GateValue = "commitius.foreign"
			case "wrong-parent":
				owner.ParentSpaceIDValue = "foreign_parent"
			}
			var ctx facade.ContextWithUser
			if kind == "absent-policy" || kind == "nil-policy" {
				bare := c.WithGateOwner(contract4authority.WithTrustedPrincipal(facade.WithSneatDB(context.Background(), db), principal), original)
				if kind == "nil-policy" {
					bare = c.WithOptedInGate(bare, producerParentGate, nil)
				}
				ctx = facade.NewContextWithUserID(bare, producerUID)
			} else {
				ctx = facade.NewContextWithUserID(c.WithGateOwner(allowed, owner), producerUID)
			}
			_, e := EnsurePrivateGroup(ctx, producerRequest())
			require.Error(t, e)
			// Failure must not expose a partial/unstamped native group. The exact healthy
			// owning request can create and then reserve an unbound contact normally.
			group, e := EnsurePrivateGroup(allowed, producerRequest())
			require.NoError(t, e)
			before := producerStored(t, allowed, db, group, "")
			_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
			require.Error(t, e)
			require.Equal(t, before, producerStored(t, allowed, db, group, ""))
			_, e = EnsurePrivateGroupContact(allowed, group, producerPeer)
			require.NoError(t, e)
		})
	}
}

func TestPrivateGroupProducerRejectsPreexistingPersonalIndexOnInitialCreation(t *testing.T) {
	ctx, db := producerFixture(t)
	owner, _ := c.GateOwnerFromContext(ctx)
	var prepared facade4spaceus.CreateSpaceParams
	abort := errors.New("observe actual valid native preparation without committing")
	require.ErrorIs(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		user, e := privateGroupCreator(ctx, tx, owner)
		if e != nil {
			return e
		}
		prepared = facade4spaceus.CreateSpaceParams{User: user, Changes: new(record.Changes)}
		if e = facade4spaceus.CreateSpaceTxWorker(ctx, tx, time.Now().UTC(), privateGroupCoreRequest(producerRequest()), &prepared); e != nil {
			return e
		}
		require.Empty(t, prepared.UserUpdates, "actual native system contract")
		require.Equal(t, coretypes.SpaceTypeTeam, prepared.Space.Data.Type)
		return abort
	}), abort)
	require.True(t, record.IsNotFound(db.Get(ctx, dbo4spaceus.NewSpaceEntry(prepared.Space.ID).Record)))
	creator := dbo4userus.NewUserEntry(producerUID)
	require.NoError(t, db.Get(ctx, creator.Record))
	original, e := json.Marshal(creator.Data)
	require.NoError(t, e)
	creator.Data.SetSpaceBrief(prepared.Space.ID, &dbo4userus.UserSpaceBrief{SpaceBrief: prepared.Space.Data.SpaceBrief, UserContactID: "leaked_personal", Roles: []string{"member"}})
	require.NoError(t, creator.Data.Validate(), "schema-valid stored personal index must still be refused")
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Set(ctx, creator.Record) }))
	before, e := json.Marshal(creator.Data)
	require.NoError(t, e)
	_, e = EnsurePrivateGroup(ctx, producerRequest())
	require.Error(t, e)
	require.True(t, record.IsNotFound(db.Get(ctx, dbo4spaceus.NewSpaceEntry(prepared.Space.ID).Record)))
	require.NoError(t, db.Get(ctx, creator.Record))
	after, e := json.Marshal(creator.Data)
	require.NoError(t, e)
	require.Equal(t, string(before), string(after))
	creator = dbo4userus.NewUserEntry(producerUID)
	require.NoError(t, json.Unmarshal(original, creator.Data))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Set(ctx, creator.Record) }))
	group, e := EnsurePrivateGroup(ctx, producerRequest())
	require.NoError(t, e)
	require.Equal(t, prepared.Space.ID, group.SpaceID)
}

func TestPrivateGroupProducerRejectsCorruptStoredRequestResolvingNewCoreCommand(t *testing.T) {
	ctx, db := producerFixture(t)
	group, e := EnsurePrivateGroup(ctx, producerRequest())
	require.NoError(t, e)
	// A matching caller DTO cannot bless internally inconsistent stored identity.
	// The other request is a legitimate NEW Core command, not an invalid Core
	// return. Contactus must refuse it while verifying the original existing scope.
	const otherRequest = "corrupt_other_creation_request"
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, facade4spaceus.SystemChildReceiptKey(group.SpaceID), []update.Update{update.ByFieldName("requestId", otherRequest)})
	}))
	altered := group
	altered.CreationRequestID = otherRequest
	before := producerStored(t, ctx, db, group, "")
	_, e = EnsurePrivateGroupContact(ctx, altered, producerPeer)
	require.Error(t, e)
	require.Equal(t, before, producerStored(t, ctx, db, group, ""))
	contactID, key := privateGroupContactIdentity(group.SpaceID, producerPeer)
	require.True(t, record.IsNotFound(db.Get(ctx, dal4contactus.NewContactEntry(group.SpaceID, contactID).Record)))
	require.True(t, record.IsNotFound(db.Get(ctx, record.NewRecordWithData(key, new(privateGroupContactPreparation)))))
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Update(ctx, facade4spaceus.SystemChildReceiptKey(group.SpaceID), []update.Update{update.ByFieldName("requestId", group.CreationRequestID)})
	}))
	_, e = EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.NoError(t, e)
}
