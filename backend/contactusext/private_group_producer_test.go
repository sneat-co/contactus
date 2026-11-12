package contactusext

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-core-modules/auth/contract4authority"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	c "github.com/sneat-co/sneat-core-modules/spaceus/contract4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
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
	// Exact owning contributor registered by Extension(), without repeating its
	// unrelated process-global linkage registration.
	facade4spaceus.RegisterContactusSpaceContributor(spaceusContactusContributor{})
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

func TestRegisteredPrivateGroupProducer(t *testing.T) {
	ctx, db := producerFixture(t)
	request := facade4contactus.PrivateGroupRequest{RequestID: producerOperation, Title: "Real contributor private group"}
	group, err := facade4contactus.EnsurePrivateGroup(ctx, request)
	require.NoError(t, err)
	replay, err := facade4contactus.EnsurePrivateGroup(ctx, request)
	require.NoError(t, err)
	require.Equal(t, group, replay)
	var receipt facade4spaceus.SystemChildReceipt
	require.NoError(t, db.Get(ctx, record.NewRecordWithData(facade4spaceus.SystemChildReceiptKey(group.SpaceID), &receipt)))
	space := dbo4spaceus.NewSpaceEntry(group.SpaceID)
	parent := dbo4spaceus.NewSpaceEntry(producerParent)
	require.NoError(t, db.GetMulti(ctx, []record.Record{space.Record, parent.Record}))
	require.Equal(t, coretypes.SpaceTypeTeam, space.Data.Type)
	require.Equal(t, producerGate, space.Data.InviteGate)
	require.Equal(t, producerParentGate, parent.Data.InviteGate)
	creator := dal4contactus.NewContactEntry(group.SpaceID, receipt.CreatorContactID)
	module := dal4contactus.NewContactusSpaceEntry(group.SpaceID)
	require.NoError(t, db.GetMulti(ctx, []record.Record{creator.Record, module.Record}))
	require.NoError(t, creator.Data.Validate())
	require.NoError(t, module.Data.Validate())
	require.Equal(t, producerGate, module.Data.PrivateMembershipGate)
	require.Empty(t, creator.Data.Accounts)
	require.NotEmpty(t, creator.Data.MembershipGeneration)
	raw, e := json.Marshal(module.Data)
	require.NoError(t, e)
	require.NotContains(t, string(raw), "system-private@example.test")
	contact, e := facade4contactus.EnsurePrivateGroupContact(ctx, group, producerPeer)
	require.NoError(t, e)
	person := dal4contactus.NewContactEntry(group.SpaceID, contact.ContactID)
	user := dbo4userus.NewUserEntry(producerPeer)
	require.NoError(t, db.GetMulti(ctx, []record.Record{person.Record, user.Record, module.Record}))
	require.NoError(t, person.Data.Validate())
	require.NoError(t, module.Data.Validate())
	require.Empty(t, person.Data.UserID)
	require.Empty(t, person.Data.Roles)
	require.False(t, person.Data.Joined)
	require.Empty(t, user.Data.SpaceIDs)
	require.Empty(t, user.Data.Spaces)
	require.NotContains(t, module.Data.UserIDs, producerPeer)
	require.Empty(t, person.Data.Accounts)
	require.Empty(t, person.Data.Emails)
	require.Empty(t, person.Data.Phones)
}
