package facade4contactus

// Harness for the space-membership conformance suite (SpecScore "Lean as
// specification" pilot, part 1). It translates between the state and
// operations of the Lean reference model (formal/, protocol in
// formal/README.md) and the real Contactus facades on an in-memory DB:
//
//   - seedMembershipDB builds a Go DB from a model state;
//   - projectMembershipDB reads a Go DB back into a model state;
//   - runMembershipOp maps one model operation onto the real facade call and
//     classifies its error with the table in classifyMembershipError.
//
// The suite itself is in membership_differential_test.go (Go against the model)
// and membership_property_test.go (properties of Go alone). Both run only when
// CONTACTUS_MEMBERSHIP_ORACLE is set; see requireMembershipSuite.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/memberremoval4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/userus/dbo4userus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/httpserver"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/strongo/delaying"
	"github.com/strongo/strongoapp/person"
	"github.com/strongo/strongoapp/with"
)

// The model's Space is "S". The Go Space IDs are distinct per server-assigned
// role set, because core-modules' server-assigned role registry is global and
// permanent per (Space, role): a Space that has `seat` reserved can never be
// the plain fixture Space again in the same test binary.
const (
	modelSpaceID            = "S"
	goMembershipSpaceID     = coretypes.SpaceID("memberspace")
	goMembershipSeatSpaceID = coretypes.SpaceID("memberseatspace")
	membershipExtensionID   = "x"
)

// ---------------------------------------------------------------------------
// Model state and operations, as the membership-oracle encodes them.

type mBrief struct {
	UserID *string  `json:"userID"`
	Roles  []string `json:"roles"`
}

type mDoc struct {
	UserID   *string  `json:"userID"`
	Roles    []string `json:"roles"`
	Status   string   `json:"status"`
	Children []string `json:"children"`
}

type mSpaceEntry struct {
	ContactID string   `json:"contactID"`
	Roles     []string `json:"roles"`
}

type mUserRecord struct {
	SpaceIDs     []string               `json:"spaceIDs"`
	Spaces       map[string]mSpaceEntry `json:"spaces"`
	DefaultSpace *string                `json:"defaultSpace"`
}

type mNotice struct {
	Extension string `json:"extension"`
	Space     string `json:"space"`
	Contact   string `json:"contact"`
	User      string `json:"user"`
}

type mState struct {
	Space          string                 `json:"space"`
	SpaceUsers     []string               `json:"spaceUsers"`
	ModuleUsers    []string               `json:"moduleUsers"`
	Briefs         map[string]mBrief      `json:"briefs"`
	Docs           map[string]mDoc        `json:"docs"`
	UserRecords    map[string]mUserRecord `json:"userRecords"`
	ServerAssigned []string               `json:"serverAssigned"`
	Extensions     []string               `json:"extensions"`
	Notices        []mNotice              `json:"notices"`
}

// mOp is one oracle operation. Optional fields are pointers or omitempty so
// that the encoded op carries exactly the keys the protocol allows for it.
type mOp struct {
	Op       string    `json:"op"`
	Caller   string    `json:"caller"`
	Roles    *[]string `json:"roles,omitempty"`
	User     string    `json:"user,omitempty"`
	ID       string    `json:"id,omitempty"`
	Contact  string    `json:"contact,omitempty"`
	Owner    bool      `json:"owner,omitempty"`
	By       string    `json:"by,omitempty"`
	Add      *[]string `json:"add,omitempty"`
	Remove   *[]string `json:"remove,omitempty"`
	Contacts []string  `json:"contacts,omitempty"`
	Status   string    `json:"status,omitempty"`
}

func (o mOp) String() string {
	b, _ := json.Marshal(o)
	return string(b)
}

// mScenario is one oracle input line. It carries no policy: the comparison
// with production runs under the model's default, Policy.today.
type mScenario struct {
	Fixture *mState `json:"fixture,omitempty"`
	Ops     []mOp   `json:"ops"`
}

type mResult struct {
	OK         bool    `json:"ok"`
	Error      string  `json:"error,omitempty"`
	Check      string  `json:"check,omitempty"`
	Reason     string  `json:"reason,omitempty"`
	State      *mState `json:"state"`
	NewContact string  `json:"newContact,omitempty"`
}

type mAnswer struct {
	OK      bool      `json:"ok"`
	Error   string    `json:"error,omitempty"`
	Results []mResult `json:"results"`
}

// class is "ok" for an allowed op, else the error class.
func (r mResult) class() string {
	if r.OK {
		return "ok"
	}
	return r.Error
}

// ---------------------------------------------------------------------------
// Builders.

func sp(s string) *string { return &s }

func rolesOf(roles ...string) []string { return append([]string{}, roles...) }

func ptrRoles(roles ...string) *[]string { r := rolesOf(roles...); return &r }

// standardMembershipFixture is the Feature's fixture (spec/features/
// space-membership, "Fixture"), with the given extensions registered.
func standardMembershipFixture(extensions ...string) mState {
	s := mState{
		Space:       modelSpaceID,
		SpaceUsers:  []string{"A", "A2", "B", "E", "C"},
		ModuleUsers: []string{"A", "A2", "B", "E", "C"},
		Briefs:      map[string]mBrief{},
		Docs:        map[string]mDoc{},
		UserRecords: map[string]mUserRecord{},
		Extensions:  append([]string{}, extensions...),
	}
	member := func(user, contact string, roles ...string) {
		s.Briefs[contact] = mBrief{UserID: sp(user), Roles: rolesOf(roles...)}
		s.Docs[contact] = mDoc{UserID: sp(user), Roles: rolesOf(roles...), Status: "active"}
		s.UserRecords[user] = mUserRecord{SpaceIDs: []string{modelSpaceID}, Spaces: map[string]mSpaceEntry{modelSpaceID: {ContactID: contact, Roles: rolesOf(roles...)}}}
	}
	member("A", "cA", "member", "creator", "owner", "contributor")
	member("A2", "cA2", "member", "owner")
	member("B", "cB", "member", "admin")
	member("E", "cE", "member", "contributor")
	member("C", "cC", "member")
	s.UserRecords["D"] = mUserRecord{SpaceIDs: []string{}, Spaces: map[string]mSpaceEntry{}}
	s.Briefs["cK"] = mBrief{Roles: rolesOf("member")}
	s.Docs["cK"] = mDoc{Roles: rolesOf("member"), Status: "active"}
	return s.normalized()
}

// clone deep-copies a state through JSON, so builders can edit freely.
func (s mState) clone() mState {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	var c mState
	if err = json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	return c.normalized()
}

func sortedSet(l []string) []string {
	out := make([]string, 0, len(l))
	for _, v := range l {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func strOrEmpty(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// normalized is the comparison form: every set sorted and deduplicated, every
// map and list non-nil, notices as a sorted set of distinct tuples (the Feature
// requires "at least once", formal/README.md "Notices"). The order of
// spaceUsers, moduleUsers and spaceIDs is not compared: the Feature does not
// require one.
func (s mState) normalized() mState {
	n := mState{
		Space:          s.Space,
		SpaceUsers:     sortedSet(s.SpaceUsers),
		ModuleUsers:    sortedSet(s.ModuleUsers),
		Briefs:         map[string]mBrief{},
		Docs:           map[string]mDoc{},
		UserRecords:    map[string]mUserRecord{},
		ServerAssigned: sortedSet(s.ServerAssigned),
		Extensions:     sortedSet(s.Extensions),
	}
	if n.Space == "" {
		n.Space = modelSpaceID
	}
	for id, b := range s.Briefs {
		n.Briefs[id] = mBrief{UserID: nilIfEmpty(strOrEmpty(b.UserID)), Roles: sortedSet(b.Roles)}
	}
	for id, d := range s.Docs {
		status := d.Status
		if status == "" {
			status = "active"
		}
		n.Docs[id] = mDoc{UserID: nilIfEmpty(strOrEmpty(d.UserID)), Roles: sortedSet(d.Roles), Status: status, Children: sortedSet(d.Children)}
	}
	for id, r := range s.UserRecords {
		spaces := map[string]mSpaceEntry{}
		for sid, e := range r.Spaces {
			spaces[sid] = mSpaceEntry{ContactID: e.ContactID, Roles: sortedSet(e.Roles)}
		}
		n.UserRecords[id] = mUserRecord{SpaceIDs: sortedSet(r.SpaceIDs), Spaces: spaces, DefaultSpace: nilIfEmpty(strOrEmpty(r.DefaultSpace))}
	}
	seen := map[mNotice]bool{}
	for _, x := range s.Notices {
		if !seen[x] {
			seen[x] = true
			n.Notices = append(n.Notices, x)
		}
	}
	sort.Slice(n.Notices, func(i, j int) bool {
		a, b := n.Notices[i], n.Notices[j]
		return fmt.Sprint(a) < fmt.Sprint(b)
	})
	if n.Notices == nil {
		n.Notices = []mNotice{}
	}
	return n
}

// diffStates lists every difference between two states, compared in full and
// in normalized form. Empty means equal.
func diffStates(want, got mState) (diffs []string) {
	w, g := want.normalized(), got.normalized()
	add := func(field string, a, b any) {
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if !bytes.Equal(ja, jb) {
			diffs = append(diffs, fmt.Sprintf("%s: want %s, got %s", field, ja, jb))
		}
	}
	add("space", w.Space, g.Space)
	add("spaceUsers", w.SpaceUsers, g.SpaceUsers)
	add("moduleUsers", w.ModuleUsers, g.ModuleUsers)
	for _, id := range unionKeys(w.Briefs, g.Briefs) {
		wb, wok := w.Briefs[id]
		gb, gok := g.Briefs[id]
		add("briefs."+id+".present", wok, gok)
		if wok && gok {
			add("briefs."+id, wb, gb)
		}
	}
	for _, id := range unionKeys(w.Docs, g.Docs) {
		wd, wok := w.Docs[id]
		gd, gok := g.Docs[id]
		add("docs."+id+".present", wok, gok)
		if wok && gok {
			add("docs."+id, wd, gd)
		}
	}
	for _, id := range unionKeys(w.UserRecords, g.UserRecords) {
		wr, wok := w.UserRecords[id]
		gr, gok := g.UserRecords[id]
		add("userRecords."+id+".present", wok, gok)
		if wok && gok {
			add("userRecords."+id, wr, gr)
		}
	}
	add("serverAssigned", w.ServerAssigned, g.ServerAssigned)
	add("extensions", w.Extensions, g.Extensions)
	add("notices", w.Notices, g.Notices)
	return diffs
}

func unionKeys[V any](a, b map[string]V) []string {
	keys := slices.Collect(maps.Keys(a))
	for k := range b {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

// ---------------------------------------------------------------------------
// The Go side: a seeded in-memory DB plus the observable notice queue.

// membershipWorld is one Go run: an in-memory DB seeded from a model state,
// the contact and user IDs the projection reads, and the member-removal hook's
// fake queue.
type membershipWorld struct {
	t        testing.TB
	ctx      context.Context
	db       *commitTrackingDB
	spaceID  coretypes.SpaceID
	contacts []string // every contact ID the projection reads
	users    []string // every user ID the projection reads
	queue    *noticeQueue
	exts     []string
	assigned []string
	edits    int // a counter so each editContact really changes the document
	requests int
	// unregister drops this world's member-removal registrations.
	unregister []func()
}

// noticeQueue stands in for Cloud Tasks for the member-removal hook. Its
// tasks become the model's notices once their proof event committed.
type noticeQueue struct {
	tasks [][]string
}

func (q *noticeQueue) ID() string          { return "membership-notice-queue" }
func (q *noticeQueue) Implementation() any { return nil }
func (q *noticeQueue) EnqueueWork(_ context.Context, _ delaying.Params, args ...any) error {
	task := make([]string, 0, len(args))
	for _, a := range args {
		task = append(task, fmt.Sprint(a))
	}
	q.tasks = append(q.tasks, task)
	return nil
}
func (q *noticeQueue) EnqueueWorkMulti(context.Context, delaying.Params, ...[]any) error {
	return errors.New("not used")
}

// commitTrackingDB records the keys written by every read-write transaction
// that committed, so a property test can assert that a refused operation
// committed nothing.
type commitTrackingDB struct {
	dal.DB
	committed []string
}

func (d *commitTrackingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	var keys []string
	err := d.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		keys = keys[:0]
		return f(ctx, &trackingTx{ReadwriteTransaction: tx, keys: &keys})
	}, options...)
	if err == nil {
		d.committed = append(d.committed, keys...)
	}
	return err
}

type trackingTx struct {
	dal.ReadwriteTransaction
	keys *[]string
}

func (tx *trackingTx) note(keys ...*record.Key) {
	for _, k := range keys {
		*tx.keys = append(*tx.keys, k.String())
	}
}
func (tx *trackingTx) Set(ctx context.Context, r record.Record) error {
	tx.note(r.Key())
	return tx.ReadwriteTransaction.Set(ctx, r)
}
func (tx *trackingTx) SetMulti(ctx context.Context, rs []record.Record) error {
	for _, r := range rs {
		tx.note(r.Key())
	}
	return tx.ReadwriteTransaction.SetMulti(ctx, rs)
}
func (tx *trackingTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	err := tx.ReadwriteTransaction.Insert(ctx, r, opts...)
	tx.note(r.Key()) // after: an insert may complete an incomplete key
	return err
}
func (tx *trackingTx) InsertMulti(ctx context.Context, rs []record.Record, opts ...dal.InsertOption) error {
	err := tx.ReadwriteTransaction.InsertMulti(ctx, rs, opts...)
	for _, r := range rs {
		tx.note(r.Key())
	}
	return err
}
func (tx *trackingTx) Delete(ctx context.Context, k *record.Key) error {
	tx.note(k)
	return tx.ReadwriteTransaction.Delete(ctx, k)
}
func (tx *trackingTx) DeleteMulti(ctx context.Context, ks []*record.Key) error {
	tx.note(ks...)
	return tx.ReadwriteTransaction.DeleteMulti(ctx, ks)
}
func (tx *trackingTx) Update(ctx context.Context, k *record.Key, u []update.Update, p ...dal.Precondition) error {
	tx.note(k)
	return tx.ReadwriteTransaction.Update(ctx, k, u, p...)
}
func (tx *trackingTx) UpdateRecord(ctx context.Context, r record.Record, u []update.Update, p ...dal.Precondition) error {
	tx.note(r.Key())
	return tx.ReadwriteTransaction.UpdateRecord(ctx, r, u, p...)
}
func (tx *trackingTx) UpdateMulti(ctx context.Context, ks []*record.Key, u []update.Update, p ...dal.Precondition) error {
	tx.note(ks...)
	return tx.ReadwriteTransaction.UpdateMulti(ctx, ks, u, p...)
}

func goSpaceIDFor(serverAssigned []string) coretypes.SpaceID {
	if len(serverAssigned) == 0 {
		return goMembershipSpaceID
	}
	if !slices.Equal(sortedSet(serverAssigned), []string{"seat"}) {
		panic("the harness reserves only {seat}; add a Go Space ID for " + strings.Join(serverAssigned, ","))
	}
	return goMembershipSeatSpaceID
}

func newMembershipBrief(name, userID string, roles []string) briefs4contactus.ContactBrief {
	b := briefs4contactus.ContactBrief{
		Type:     briefs4contactus.ContactTypePerson,
		Gender:   dbmodels.GenderUnknown,
		AgeGroup: dbmodels.AgeGroupAdult,
		Names:    &person.NameFields{FirstName: name},
	}
	b.UserID = userID
	b.Joined = userID != ""
	b.Roles = append([]string{}, roles...)
	return b
}

// seedMembershipDB builds the Go world for a model state. A contact's brief
// and document are written as the state says, including drifted ones (a brief
// and a document binding different users), because the facades read them as
// stored.
func seedMembershipDB(t testing.TB, s mState) *membershipWorld {
	t.Helper()
	s = s.normalized()
	spaceID := goSpaceIDFor(s.ServerAssigned)
	for _, role := range s.ServerAssigned {
		if err := facade4invitus.RegisterServerAssignedSpaceRole(spaceID, role); err != nil {
			t.Fatalf("register server-assigned role %q: %v", role, err)
		}
	}
	db := &commitTrackingDB{DB: sneatcoretesting.NewInMemoryTestDB()}
	now := time.Now()

	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeGroup
	space.Data.Title = "Membership pilot"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = "seed"
	space.Data.IncreaseVersion(now, "seed")
	space.Data.UserIDs = append([]string{}, s.SpaceUsers...)
	if err := space.Data.Validate(); err != nil {
		t.Fatalf("seed space invalid: %v", err)
	}
	records := []record.Record{space.Record}

	module := dal4contactus.NewContactusSpaceEntry(spaceID)
	module.Data.UserIDs = append([]string{}, s.ModuleUsers...)
	for id, b := range s.Briefs {
		brief := newMembershipBrief(id, strOrEmpty(b.UserID), b.Roles)
		module.Data.AddContact(id, &brief)
	}
	if err := module.Data.Validate(); err != nil {
		t.Fatalf("seed module invalid: %v", err)
	}
	records = append(records, module.Record)

	w := &membershipWorld{t: t, db: db, spaceID: spaceID, exts: s.Extensions, assigned: s.ServerAssigned}
	for id, d := range s.Docs {
		contact := dal4contactus.NewContactEntry(spaceID, id)
		contact.Data.ContactBrief = newMembershipBrief(id, strOrEmpty(d.UserID), d.Roles)
		contact.Data.Status = d.Status
		contact.Data.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		contact.Data.CreatedAt = now
		contact.Data.CreatedBy = "seed"
		contact.Data.CountryID = with.UnknownCountryID
		contact.Data.RotateAuthorityGenerations()
		for _, child := range d.Children {
			childRef := &briefs4contactus.ContactBrief{}
			childRef.RelatedAs = RelatedAsChild
			if contact.Data.Contacts == nil {
				contact.Data.Contacts = map[string]*briefs4contactus.ContactBrief{}
			}
			contact.Data.Contacts[string(dbmodels.NewSpaceItemID(spaceID, child))] = childRef
		}
		if err := contact.Data.Validate(); err != nil {
			t.Fatalf("seed contact %s invalid: %v", id, err)
		}
		records = append(records, contact.Record)
	}
	for id, r := range s.UserRecords {
		data := &dbo4userus.UserDbo{
			ContactBase: briefs4contactus.ContactBase{
				ContactBrief: newMembershipBrief(id, "", nil),
				Status:       dbmodels.StatusActive,
			},
			Created: dbmodels.CreatedInfo{Client: dbmodels.RemoteClientInfo{HostOrApp: "unit-test", RemoteAddr: "127.0.0.1"}},
		}
		data.CountryID = with.UnknownCountryID
		for _, sid := range r.SpaceIDs {
			data.SpaceIDs = append(data.SpaceIDs, string(goSpaceForModel(spaceID, sid)))
		}
		for sid, e := range r.Spaces {
			if data.Spaces == nil {
				data.Spaces = map[string]*dbo4userus.UserSpaceBrief{}
			}
			data.Spaces[string(goSpaceForModel(spaceID, sid))] = &dbo4userus.UserSpaceBrief{
				SpaceBrief:    space.Data.SpaceBrief,
				UserContactID: e.ContactID,
				Roles:         append([]string{}, e.Roles...),
			}
		}
		if r.DefaultSpace != nil {
			data.DefaultSpaceID = string(goSpaceForModel(spaceID, *r.DefaultSpace))
		}
		user := dbo4userus.NewUserEntryWithDbo(id, data)
		if err := user.Data.Validate(); err != nil {
			t.Fatalf("seed user %s invalid: %v", id, err)
		}
		records = append(records, user.Record)
	}
	if err := db.DB.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.InsertMulti(ctx, records)
	}); err != nil {
		t.Fatalf("seed membership DB: %v", err)
	}
	w.ctx = facade.WithSneatDB(context.Background(), db)
	w.contacts = sortedSet(append(slices.Collect(maps.Keys(s.Briefs)), slices.Collect(maps.Keys(s.Docs))...))
	w.users = sortedSet(append(append(slices.Collect(maps.Keys(s.UserRecords)), s.SpaceUsers...), s.ModuleUsers...))
	w.installNoticeQueue()
	return w
}

func goSpaceForModel(goSpace coretypes.SpaceID, modelSpace string) coretypes.SpaceID {
	if modelSpace == modelSpaceID {
		return goSpace
	}
	return coretypes.SpaceID(modelSpace)
}

func (w *membershipWorld) modelSpaceFor(goSpace string) string {
	if goSpace == string(w.spaceID) {
		return modelSpaceID
	}
	return goSpace
}

// installNoticeQueue registers the state's extensions with the member-removal
// hook and wires its delayed function to the fake queue. The registry is
// package-global, so the suite never runs in parallel.
func (w *membershipWorld) installNoticeQueue() {
	w.queue = &noticeQueue{}
	memberremoval4contactus.InitDelays(func(string, any) delaying.Delayer { return w.queue })
	for _, ext := range w.exts {
		w.unregister = append(w.unregister, memberremoval4contactus.RegisterHandler(coretypes.ExtID(ext), func(context.Context, memberremoval4contactus.MemberRemoval) error { return nil }))
	}
	if c, ok := w.t.(interface{ Cleanup(func()) }); ok {
		c.Cleanup(w.close)
	}
}

// close unregisters the world's extensions. Worlds are created in loops inside
// one test, and a second registration of an extension ID panics while the
// first exists. Calling it twice is harmless.
func (w *membershipWorld) close() {
	for _, f := range w.unregister {
		f()
	}
	w.unregister = nil
}

// ---------------------------------------------------------------------------
// Projection: the Go DB read back as a model state.

func (w *membershipWorld) project() mState {
	w.t.Helper()
	ctx := context.Background()
	s := mState{
		Space:          modelSpaceID,
		Briefs:         map[string]mBrief{},
		Docs:           map[string]mDoc{},
		UserRecords:    map[string]mUserRecord{},
		ServerAssigned: w.assigned,
		Extensions:     w.exts,
	}
	space := dbo4spaceus.NewSpaceEntry(w.spaceID)
	if err := w.db.Get(ctx, space.Record); err != nil {
		w.t.Fatalf("project: read space: %v", err)
	}
	s.SpaceUsers = append([]string{}, space.Data.UserIDs...)
	module := dal4contactus.NewContactusSpaceEntry(w.spaceID)
	if err := w.db.Get(ctx, module.Record); err != nil {
		w.t.Fatalf("project: read module: %v", err)
	}
	s.ModuleUsers = append([]string{}, module.Data.UserIDs...)
	for id, b := range module.Data.Contacts {
		s.Briefs[id] = mBrief{UserID: nilIfEmpty(b.UserID), Roles: append([]string{}, b.Roles...)}
		w.noteContact(id)
		w.noteUser(b.UserID)
	}
	for _, id := range w.contacts {
		contact := dal4contactus.NewContactEntry(w.spaceID, id)
		if err := w.db.Get(ctx, contact.Record); err != nil {
			if record.IsNotFound(err) {
				continue
			}
			w.t.Fatalf("project: read contact %s: %v", id, err)
		}
		var children []string
		for ref, rel := range contact.Data.Contacts {
			if rel != nil && rel.RelatedAs == RelatedAsChild {
				children = append(children, dbmodels.SpaceItemID(ref).ItemID())
			}
		}
		s.Docs[id] = mDoc{UserID: nilIfEmpty(contact.Data.UserID), Roles: append([]string{}, contact.Data.Roles...), Status: contact.Data.Status, Children: children}
		w.noteUser(contact.Data.UserID)
	}
	for _, id := range w.users {
		user := dbo4userus.NewUserEntry(id)
		if err := w.db.Get(ctx, user.Record); err != nil {
			if record.IsNotFound(err) {
				continue
			}
			w.t.Fatalf("project: read user %s: %v", id, err)
		}
		r := mUserRecord{Spaces: map[string]mSpaceEntry{}, DefaultSpace: nilIfEmpty(user.Data.DefaultSpaceID)}
		for _, sid := range user.Data.SpaceIDs {
			r.SpaceIDs = append(r.SpaceIDs, w.modelSpaceFor(sid))
		}
		for sid, e := range user.Data.Spaces {
			if e == nil {
				continue
			}
			r.Spaces[w.modelSpaceFor(sid)] = mSpaceEntry{ContactID: e.UserContactID, Roles: append([]string{}, e.Roles...)}
		}
		if r.DefaultSpace != nil {
			r.DefaultSpace = sp(w.modelSpaceFor(*r.DefaultSpace))
		}
		s.UserRecords[id] = r
	}
	return s.normalized()
}

func (w *membershipWorld) noteContact(id string) {
	if id != "" && !slices.Contains(w.contacts, id) {
		w.contacts = append(w.contacts, id)
	}
}

func (w *membershipWorld) noteUser(id string) {
	if id != "" && !slices.Contains(w.users, id) {
		w.users = append(w.users, id)
	}
}

// committedNotices turns the queue's tasks from index `from` on into model
// notices, keeping only those whose proof event exists: a task enqueued by a
// transaction that then failed has no committed proof (memberremoval4contactus
// drops it at delivery), so it is not a notice.
func (w *membershipWorld) committedNotices(from int) []mNotice {
	w.t.Helper()
	var out []mNotice
	for _, task := range w.queue.tasks[from:] {
		// extID, spaceID, contactID, userID, proofEventID, changedAt
		if len(task) != 6 {
			w.t.Fatalf("member-removal task has %d args, want 6: %v", len(task), task)
		}
		event := record.NewRecordWithData(memberremoval4contactus.AuthorityEventKey(coretypes.SpaceID(task[1]), task[4]), new(contract4contactus.ContactAuthorityEvent))
		if err := w.db.Get(context.Background(), event); err != nil {
			if record.IsNotFound(err) {
				continue
			}
			w.t.Fatalf("read proof event %s: %v", task[4], err)
		}
		out = append(out, mNotice{Extension: task[0], Space: w.modelSpaceFor(task[1]), Contact: task[2], User: task[3]})
	}
	return out
}

// ---------------------------------------------------------------------------
// Operations: one model op onto one real facade call.

// Error classes, as formal/README.md names them, plus Panic, which the model
// has no counterpart for and is always a finding.
const (
	classOK           = "ok"
	classUnauthorized = "Unauthorized"
	classForbidden    = "Forbidden"
	classBadRequest   = "BadRequest"
	classOther        = "Other"
	classPanic        = "Panic"
)

// classifyMembershipError is the error table. It is the HTTP layer's own
// precedence (sneat-go-core httpserver/errors_handling.go HandleError), so the
// class is the status a client would see:
//
//	httpserver.IsBadRequestError  (validation bad-request errors, facade.ErrBadRequest) -> BadRequest (400)
//	httpserver.IsUnauthorizedError (facade.ErrUnauthorized, incl. ErrNotSpaceMember)   -> Unauthorized (401)
//	httpserver.IsForbiddenError   (facade.ErrForbidden)                                 -> Forbidden (403)
//	anything else                                                                       -> Other (500)
func classifyMembershipError(err error) string {
	switch {
	case err == nil:
		return classOK
	case httpserver.IsBadRequestError(err):
		return classBadRequest
	case httpserver.IsUnauthorizedError(err):
		return classUnauthorized
	case httpserver.IsForbiddenError(err):
		return classForbidden
	default:
		return classOther
	}
}

// goStep is what one Go op did.
type goStep struct {
	class      string
	err        string
	newContact string
	notices    []mNotice
	committed  []string // keys written by committed transactions
}

func (w *membershipWorld) spaceRequest() dto4spaceus.SpaceRequest {
	return dto4spaceus.SpaceRequest{SpaceID: w.spaceID}
}

func (w *membershipWorld) contactRequest(contactID string) dto4contactus.ContactRequest {
	return dto4contactus.ContactRequest{SpaceRequest: w.spaceRequest(), ContactID: contactID}
}

func derefRoles(r *[]string) []string {
	if r == nil {
		return nil
	}
	return append([]string{}, (*r)...)
}

// newPerson is the person part of a create request. The model has no names;
// the nickname makes the server's ID choice (person.GenerateIDFromNameOrRandom
// takes an unused nickname as is) equal to the op's `id`, so both sides name
// the new contact alike. runOp checks that it did.
func newPerson(id, user string, roles []string) dto4contactus.CreatePersonRequest {
	p := dto4contactus.CreatePersonRequest{}
	p.ContactBrief = newMembershipBrief("New", user, roles)
	p.Names = &person.NameFields{FirstName: "New", NickName: id}
	p.AgeGroup = dbmodels.AgeGroupUnknown
	p.Status = dbmodels.StatusActive
	return p
}

// validator is a request the HTTP route validates while decoding its body,
// before the facade's space worker runs check 0 (sneat-go-core
// apicore/request_validation.go). UpdateContact validates only inside its
// worker, after check 0; runOp validates first, as the route does.
// routeDecode sends req through the route's own body decoder
// (apicore.DecodeRequestBody: JSON decoding, then the request's Validate,
// whose every failure the route answers 400) and leaves the decoded request
// in req. A refusal is classified by the HTTP status the decoder wrote.
func routeDecode[T any, PT interface {
	*T
	facade.Request
}](method string, req PT) (class string, err error) {
	body, err := json.Marshal(req)
	if err != nil {
		return classOther, err
	}
	var zero T
	*req = zero
	r := httptest.NewRequest(method, "/", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	if err = apicore.DecodeRequestBody(rec, r, req); err == nil {
		return "", nil
	}
	switch rec.Code {
	case http.StatusBadRequest:
		return classBadRequest, err
	case http.StatusUnauthorized:
		return classUnauthorized, err
	case http.StatusForbidden:
		return classForbidden, err
	default:
		return classOther, err
	}
}

// runOp applies one model op to the Go world the way the route does: the
// request body goes through the route's own decoder first (it validates
// before check 0), then the decoded request goes to the facade the route
// calls. The mapping:
//
//	createMember   -> CreateMember            (POST create_member)
//	createContact  -> CreateContact(_, false) (POST create_contact, body ClientCreateContactRequest)
//	ensureMember   -> EnsureSpaceMember       (internal facade, no route: no decoder)
//	setRoles       -> UpdateContact{Roles}    (POST update_contact)
//	editContact    -> UpdateContact{Names}    (POST update_contact, a new first name each time)
//	removeMember   -> RemoveSpaceMember       (POST remove_space_member)
//	archiveContact -> ArchiveContact          (POST archive_contact)
//	setStatus      -> SetContactsStatus       (POST set_contacts_status)
//	deleteContact  -> DeleteContact           (DELETE delete_contact)
func (w *membershipWorld) runOp(op mOp) (step goStep) {
	w.t.Helper()
	from := len(w.queue.tasks)
	committedFrom := len(w.db.committed)
	ctx := userCtx(w.ctx, op.Caller)
	var err error
	var decode func() (string, error) // the route's body decoder; nil for an internal facade
	var call func() error
	switch op.Op {
	case "createMember":
		req := dal4contactus.CreateMemberRequest{SpaceRequest: w.spaceRequest(), CreatePersonRequest: newPerson(op.ID, op.User, derefRoles(op.Roles))}
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error {
			contact, e := CreateMember(ctx, req)
			step.newContact = contact.ID
			return e
		}
	case "createContact":
		p := newPerson(op.ID, op.User, nil)
		// The route's own body type (dto4contactus.ClientCreateContactRequest).
		req := dto4contactus.ClientCreateContactRequest{CreateContactRequest: dto4contactus.CreateContactRequest{SpaceRequest: w.spaceRequest(), Type: briefs4contactus.ContactTypePerson, Status: dbmodels.StatusActive, Person: &p}}
		req.Roles = derefRoles(op.Roles)
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error {
			contact, e := CreateContact(ctx, false, req.CreateContactRequest)
			step.newContact = contact.ID
			return e
		}
	case "ensureMember":
		w.requests++
		req := dto4contactus.EnsureSpaceMemberRequest{
			ContactRequest: w.contactRequest(op.Contact),
			RequestID:      "membership-pilot-" + strconv.Itoa(w.requests),
			UserID:         op.User,
			Owner:          op.Owner,
			Authorisation:  dto4contactus.SpaceMembershipAuthorisation(op.By),
		}
		call = func() error { return EnsureSpaceMember(ctx, req) }
	case "setRoles":
		req := dto4contactus.UpdateContactRequest{ContactRequest: w.contactRequest(op.Contact), Roles: &dto4contactus.SetRolesRequest{Add: derefRoles(op.Add), Remove: derefRoles(op.Remove)}}
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error { _, _, _, e := UpdateContact(ctx, req); return e }
	case "editContact":
		w.edits++
		req := dto4contactus.UpdateContactRequest{ContactRequest: w.contactRequest(op.Contact), Names: &person.NameFields{FirstName: "Edited" + strconv.Itoa(w.edits)}}
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error { _, _, _, e := UpdateContact(ctx, req); return e }
	case "removeMember":
		req := w.contactRequest(op.Contact)
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error { return RemoveSpaceMember(ctx, req) }
	case "archiveContact":
		req := w.contactRequest(op.Contact)
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error { return ArchiveContact(ctx, req) }
	case "setStatus":
		req := dto4contactus.SetContactsStatusRequest{ContactsRequest: dto4contactus.ContactsRequest{SpaceRequest: w.spaceRequest(), ContactIDs: op.Contacts}, Status: op.Status}
		decode = func() (string, error) { return routeDecode(http.MethodPost, &req) }
		call = func() error { return SetContactsStatus(ctx, req) }
	case "deleteContact":
		req := w.contactRequest(op.Contact)
		decode = func() (string, error) { return routeDecode(http.MethodDelete, &req) }
		call = func() error { return DeleteContact(ctx, req) }
	default:
		w.t.Fatalf("harness: unknown op %q", op.Op)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				step.class = classPanic
				step.err = fmt.Sprint(r)
			}
		}()
		if decode != nil {
			if step.class, err = decode(); err != nil {
				step.err = err.Error()
				return
			}
		}
		err = call()
	}()
	if step.class == "" {
		step.class = classifyMembershipError(err)
		if err != nil {
			step.err = err.Error()
		}
	}
	if step.class != classOK {
		step.newContact = ""
	}
	if step.newContact != "" {
		if op.ID != "" && step.newContact != op.ID {
			w.t.Fatalf("harness: server chose contact ID %q, the op named %q (nickname-based ID choice changed?)", step.newContact, op.ID)
		}
		w.noteContact(step.newContact)
	}
	for _, id := range append(append([]string{op.Contact}, op.Contacts...), op.ID) {
		w.noteContact(id)
	}
	w.noteUser(op.User)
	step.notices = w.committedNotices(from)
	step.committed = append([]string{}, w.db.committed[committedFrom:]...)
	return step
}

// stateWithNotices is the projected state with this step's notices, in the
// shape of an oracle result whose fixture had none.
func stateWithNotices(s mState, notices []mNotice) mState {
	s = s.clone()
	s.Notices = append([]mNotice{}, notices...)
	return s.normalized()
}

// ---------------------------------------------------------------------------
// The oracle.

// requireMembershipSuite gates the suite: unset -> the test does not run (so
// plain `go test ./...` and the coverage gate are unaffected); set to a path
// that is not an executable file -> FAIL, never skip.
func requireMembershipSuite(t *testing.T) string {
	t.Helper()
	path, set := os.LookupEnv("CONTACTUS_MEMBERSHIP_ORACLE")
	if !set {
		t.Skip("CONTACTUS_MEMBERSHIP_ORACLE is not set: the space-membership conformance suite does not run (see formal/README.md)")
	}
	if path == "" {
		t.Fatal("INCONCLUSIVE: CONTACTUS_MEMBERSHIP_ORACLE is set but empty; unset it to skip the suite, or point it at the membership-oracle binary")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("INCONCLUSIVE: CONTACTUS_MEMBERSHIP_ORACLE=%s is not available (%v); run `lake build membership-oracle` in formal/", path, err)
	}
	if info.IsDir() || info.Mode()&0o111 == 0 {
		t.Fatalf("INCONCLUSIVE: CONTACTUS_MEMBERSHIP_ORACLE=%s is not an executable file", path)
	}
	return path
}

// runOracle sends every scenario as one line and returns one answer per line.
// A protocol error (exit 2, an answer without results) fails the test.
func runOracle(t *testing.T, oracle string, scenarios []mScenario) []mAnswer {
	t.Helper()
	if len(scenarios) == 0 {
		return nil
	}
	var in bytes.Buffer
	enc := json.NewEncoder(&in)
	for _, s := range scenarios {
		if err := enc.Encode(s); err != nil {
			t.Fatalf("encode scenario: %v", err)
		}
	}
	cmd := exec.Command(oracle)
	cmd.Stdin = &in
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		// Show the first protocol error, if any.
		sc := bufio.NewScanner(bytes.NewReader(out))
		sc.Buffer(make([]byte, 1<<20), 64<<20)
		for i := 0; sc.Scan(); i++ {
			if strings.Contains(sc.Text(), `"bad-request:`) {
				b, _ := json.Marshal(scenarios[i])
				t.Fatalf("oracle protocol error on line %d: %s\n  scenario: %s", i+1, sc.Text(), b)
			}
		}
		t.Fatalf("oracle failed: %v\n%s", err, stderr.String())
	}
	answers := make([]mAnswer, 0, len(scenarios))
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var a mAnswer
		if err := json.Unmarshal(sc.Bytes(), &a); err != nil {
			t.Fatalf("bad oracle output line %d: %v", len(answers)+1, err)
		}
		if !a.OK || len(a.Results) != len(scenarios[len(answers)].Ops) {
			t.Fatalf("oracle answer %d is not a valid scenario answer (%s): %s", len(answers)+1, a.Error, sc.Text())
		}
		answers = append(answers, a)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read oracle output: %v", err)
	}
	if len(answers) != len(scenarios) {
		t.Fatalf("oracle answered %d of %d scenarios", len(answers), len(scenarios))
	}
	return answers
}

// stepScenario is the oracle question for one Go step: the model applied to
// Go's own pre-state (with no notices yet), today's policy.
func stepScenario(pre mState, op mOp) mScenario {
	fixture := pre.clone()
	fixture.Notices = []mNotice{}
	return mScenario{Fixture: &fixture, Ops: []mOp{op}}
}
