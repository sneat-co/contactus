package contactusext

import (
	"context"
	"errors"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/facade4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

func TestProvisionPrivateRoleSpace(t *testing.T) {
	ctx := context.Background()
	db := sneatcoretesting.NewMemoryDB()
	facade4spaceus.RegisterContactusSpaceContributor(spaceusContactusContributor{})
	plan := PrivateRoleSpace{SpaceID: "operators", Title: "Operators", FounderID: "fixtureA", OwnerIDs: []string{"fixtureA", "fixtureB"}, Role: "restricted_review"}
	require.NoError(t, facade4invitus.RegisterServerAssignedSpaceRole(plan.SpaceID, plan.Role))
	for _, alter := range []func(*PrivateRoleSpace){
		func(p *PrivateRoleSpace) { p.OwnerIDs = nil }, func(p *PrivateRoleSpace) { p.OwnerIDs = []string{p.FounderID, p.FounderID} },
		func(p *PrivateRoleSpace) { p.FounderID = "different" }, func(p *PrivateRoleSpace) { p.OriginalEpoch = "bad" },
		func(p *PrivateRoleSpace) { p.Role = "observer" }, func(p *PrivateRoleSpace) { p.OwnerIDs = []string{p.FounderID, "/"} },
	} {
		bad := plan
		alter(&bad)
		epoch, err := ProvisionPrivateRoleSpace(ctx, db, bad)
		require.ErrorIs(t, err, ErrPrivateSpaceConflict)
		require.Empty(t, epoch)
	}
	// A partial previous root deletion cannot bootstrap another role authority.
	orphan := dal4contactus.NewContactEntry(plan.SpaceID, "orphan")
	orphan.Record = record.NewRecordWithData(orphan.Key, map[string]any{"title": "orphan"})
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Insert(ctx, orphan.Record) }))
	_, err := ProvisionPrivateRoleSpace(ctx, db, plan)
	require.ErrorIs(t, err, ErrPrivateSpaceConflict)
	require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, orphan.Key) }))
	seedRoleSpaceUsers(t, db, plan)
	epoch, err := ProvisionPrivateRoleSpace(ctx, db, plan)
	require.NoError(t, err)
	plan.OriginalEpoch = epoch
	again, err := ProvisionPrivateRoleSpace(ctx, db, plan)
	require.NoError(t, err)
	require.Equal(t, epoch, again)
	member, err := dal4contactus.ReadMemberRoomAuthority(ctx, db, plan.SpaceID, plan.OwnerIDs[1])
	require.NoError(t, err)
	module := dal4contactus.NewContactusSpaceEntry(plan.SpaceID)
	contact := dal4contactus.NewContactEntry(plan.SpaceID, member.ContactID)
	space := dbo4spaceus.NewSpaceEntry(plan.SpaceID)
	user := dbo4userus.NewUserEntry(plan.OwnerIDs[1])
	withoutOwner := []string{"member", plan.Role, "contributor"}
	for _, field := range []struct {
		key   *record.Key
		path  []string
		value any
	}{
		{module.Key, []string{"contacts", member.ContactID, "roles"}, withoutOwner},
		{contact.Key, []string{"roles"}, withoutOwner},
		{user.Key, []string{"spaces", string(plan.SpaceID), "roles"}, withoutOwner},
		{user.Key, []string{"spaces", string(plan.SpaceID), "status"}, "archived"},
		{space.Key, []string{"status"}, "archived"},
	} {
		err = db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			if e := tx.Update(ctx, field.key, []update.Update{update.ByFieldPath(field.path, field.value)}); e != nil {
				return e
			}
			return nil
		})
		require.NoError(t, err)
		got, e := ProvisionPrivateRoleSpace(ctx, db, plan)
		require.Error(t, e)
		require.Empty(t, got)
		prior := any([]string{"member", "owner", "contributor", plan.Role})
		if field.path[len(field.path)-1] == "status" {
			prior = "active"
		}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Update(ctx, field.key, []update.Update{update.ByFieldPath(field.path, prior)})
		}))
	}
}

func seedRoleSpaceUsers(t *testing.T, db dal.DB, plan PrivateRoleSpace) {
	t.Helper()
	ctx := context.Background()
	for _, uid := range plan.OwnerIDs {
		u := dbo4userus.NewUserEntry(uid)
		u.Data.ContactBrief = briefs4contactus.ContactBrief{Type: briefs4contactus.ContactTypePerson, Gender: dbmodels.GenderUnknown, AgeGroup: dbmodels.AgeGroupAdult, Names: &person.NameFields{FirstName: "Fixture"}}
		u.Data.Status = dbmodels.StatusActive
		u.Data.CountryID = with.UnknownCountryID
		u.Data.Created.Client = dbmodels.RemoteClientInfo{HostOrApp: "fixture", RemoteAddr: "127.0.0.1"}
		require.NoError(t, db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Insert(ctx, u.Record) }))
	}
}

type operatorFaultDB struct {
	dal.DB
	wrap func(dal.ReadwriteTransaction) dal.ReadwriteTransaction
}

func (d operatorFaultDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, opts ...dal.TransactionOption) error {
	return d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error { return f(ctx, d.wrap(tx)) }, opts...)
}

type roleFaultTx struct {
	dal.ReadwriteTransaction
	get                func(context.Context, record.Record) error
	queryErr, writeErr error
}

func (t roleFaultTx) Get(ctx context.Context, r record.Record) error {
	if t.get != nil {
		return t.get(ctx, r)
	}
	return t.ReadwriteTransaction.Get(ctx, r)
}
func (t roleFaultTx) ExecuteQueryToRecordsReader(ctx context.Context, q dal.Query) (dal.RecordsReader, error) {
	if t.queryErr != nil {
		return nil, t.queryErr
	}
	return t.ReadwriteTransaction.ExecuteQueryToRecordsReader(ctx, q)
}
func (t roleFaultTx) Update(ctx context.Context, k *record.Key, u []update.Update, opts ...dal.Precondition) error {
	if t.writeErr != nil {
		return t.writeErr
	}
	return t.ReadwriteTransaction.Update(ctx, k, u, opts...)
}

type incompleteContributor struct{ missingCreator bool }

func (c incompleteContributor) BuildSpaceCreationRecords(s coretypes.SpaceID, id string, b briefs4contactus.ContactBrief, now time.Time, actor string) ([]record.Record, error) {
	if c.missingCreator {
		return nil, nil
	}
	rows, err := (spaceusContactusContributor{}).BuildSpaceCreationRecords(s, id, b, now, actor)
	if err == nil {
		rows[0].Data().(*dbo4contactus.ContactusSpaceDbo).Contacts = map[string]*briefs4contactus.ContactBrief{}
	}
	return rows, err
}

func TestPrivateRoleSpaceRefusesIncompleteInputsAndTransaction(t *testing.T) {
	ctx := context.Background()
	plan := PrivateRoleSpace{SpaceID: "roleproof", Title: "Roleproof", FounderID: "fixtureA", OwnerIDs: []string{"fixtureA", "fixtureB"}, Role: "restricted_review"}
	require.NoError(t, facade4invitus.RegisterServerAssignedSpaceRole(plan.SpaceID, plan.Role))
	facade4spaceus.RegisterContactusSpaceContributor(spaceusContactusContributor{})
	db := sneatcoretesting.NewMemoryDB()
	injected := errors.New("operator fault")
	space := dbo4spaceus.NewSpaceEntry(plan.SpaceID)
	run := func(db dal.DB, p PrivateRoleSpace) error {
		epoch, err := ProvisionPrivateRoleSpace(ctx, db, p)
		require.Empty(t, epoch)
		require.Error(t, err)
		return err
	}
	restore := func() { require.True(t, record.IsNotFound(db.Get(ctx, space.Record))) }
	withGet := func(key *record.Key, mutate func(record.Record) error) dal.DB {
		return operatorFaultDB{db, func(tx dal.ReadwriteTransaction) dal.ReadwriteTransaction {
			return roleFaultTx{ReadwriteTransaction: tx, get: func(c context.Context, r record.Record) error {
				if r.Key().Equal(key) {
					if e := tx.Get(c, r); e != nil && !record.IsNotFound(e) {
						return e
					}
					return mutate(r)
				}
				return tx.Get(c, r)
			}}
		}}
	}
	_ = run(db, plan)
	wrong := plan
	wrong.OriginalEpoch = "0123456789abcdef0123456789abcdef"
	_ = run(db, wrong)
	require.ErrorIs(t, run(withGet(space.Key, func(record.Record) error { return injected }), plan), injected)
	require.ErrorIs(t, run(operatorFaultDB{db, func(tx dal.ReadwriteTransaction) dal.ReadwriteTransaction {
		return roleFaultTx{ReadwriteTransaction: tx, queryErr: injected}
	}}, plan), injected)
	seedRoleSpaceUsers(t, db, plan)
	wrong = plan
	wrong.Title = "  "
	_ = run(db, wrong)
	wrong = plan
	wrong.Title = "Different slug"
	_ = run(db, wrong)
	coowner := dbo4userus.NewUserEntry(plan.OwnerIDs[1])
	for _, mutation := range []func(*dbo4userus.UserDbo){
		func(u *dbo4userus.UserDbo) { u.Status = dbmodels.StatusArchived },
		func(u *dbo4userus.UserDbo) { u.Created.Client = dbmodels.RemoteClientInfo{} },
		func(u *dbo4userus.UserDbo) { u.Type = "unknown" },
		func(u *dbo4userus.UserDbo) { u.CountryID = "??not a country??" },
	} {
		_ = run(withGet(coowner.Key, func(r record.Record) error { mutation(r.Data().(*dbo4userus.UserDbo)); return nil }), plan)
		restore()
	}
	facade4spaceus.RegisterContactusSpaceContributor(nil)
	_ = run(db, plan)
	for _, bad := range []incompleteContributor{{true}, {false}} {
		facade4spaceus.RegisterContactusSpaceContributor(bad)
		_ = run(db, plan)
		restore()
	}
	facade4spaceus.RegisterContactusSpaceContributor(spaceusContactusContributor{})
	old := generateRoleContactID
	generateRoleContactID = func(*person.NameFields, []string) (string, error) { return "", injected }
	require.ErrorIs(t, run(db, plan), injected)
	generateRoleContactID = old
	require.ErrorIs(t, run(operatorFaultDB{db, func(tx dal.ReadwriteTransaction) dal.ReadwriteTransaction {
		return roleFaultTx{ReadwriteTransaction: tx, writeErr: injected}
	}}, plan), injected)
	restore()
	epoch, err := ProvisionPrivateRoleSpace(ctx, db, plan)
	require.NoError(t, err)
	_ = run(db, plan)
	plan.OriginalEpoch = epoch
	mod := dal4contactus.NewContactusSpaceEntry(plan.SpaceID)
	require.ErrorIs(t, run(withGet(mod.Key, func(record.Record) error { return injected }), plan), injected)
	require.ErrorIs(t, run(withGet(mod.Key, func(r record.Record) error {
		r.Data().(*dbo4contactus.ContactusSpaceDbo).Contacts["other"] = &briefs4contactus.ContactBrief{RolesField: with.RolesField{Roles: []string{plan.Role}}}
		return nil
	}), plan), ErrPrivateSpaceConflict)
}
