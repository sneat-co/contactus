// Package memberremoval4contactus is Contactus's generic, durable
// member-removal hook.
//
// An extension registers a Handler. Whenever a Contactus write ends a user's
// membership of a Space through a contact (the contact is removed from the
// Space, archived, deleted, loses the member role, or is rebound to another
// user), the writing transaction enqueues one delayed Cloud Task per
// registered extension BEFORE it commits. The task runs Delay later, checks
// that the change really committed, and only then calls the handler.
//
// Contract for handlers:
//
//   - A call means only "this user was not a member of this Space through
//     this contact at some point after ChangedAt". The user may have rejoined
//     since; a handler must act only on what existed before ChangedAt (for
//     example, release a seat assigned before it, keep one assigned after).
//   - Delivery is at least once. A handler is called again after any error
//     (the task is retried until it succeeds) and may be called more than once
//     for one departure, so it must be idempotent.
//   - ChangedAt is read from the clock inside the transaction attempt, after
//     its reads and just before it commits, so the commit follows ChangedAt by
//     at most the rest of that attempt.
package memberremoval4contactus

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dal-go/record"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/delaying"
	"github.com/strongo/logus"
)

const (
	// Queue is the Cloud Tasks queue the hook's tasks run on. The host must
	// provision it without an attempt limit and without a maximum retry
	// duration, because a task retries until its extension succeeds.
	Queue = "contactus-member-removal"

	// Delay is how long after the removing transaction a task runs. It is
	// longer than a Firestore transaction attempt can run (270 seconds), so a
	// committed change is visible by then, and an attempt that never committed
	// is final.
	Delay = 5 * time.Minute

	delayedFuncKey = "delayedContactusMemberRemoval"
	taskPath       = "ContactusMemberRemoval"
)

// MemberRemoval is what a registered extension receives.
type MemberRemoval struct {
	SpaceID   coretypes.SpaceID
	UserID    string
	ContactID string
	ChangedAt time.Time
}

// Handler is an extension's reaction to a member removal. See the package
// documentation for the contract every handler must honour.
type Handler func(ctx context.Context, removal MemberRemoval) error

// Departure is what a Contactus writer reports, inside its transaction, when
// a user stops being a member of a Space through a contact.
type Departure struct {
	SpaceID   coretypes.SpaceID
	ContactID string
	UserID    string
	// ProofEventID is the ID of the contact authority event the same
	// transaction inserts. The event is immutable and its ID depends on
	// authority epochs drawn fresh for each transaction attempt, so it exists
	// if and only if this attempt committed. Empty only when the transaction
	// has no contact record to write an event for; the task then checks the
	// Space's user list instead.
	ProofEventID string
}

var (
	mu       sync.RWMutex
	handlers = map[coretypes.ExtID]Handler{}
	delayer  delaying.Delayer

	// Seams for tests.
	now   = time.Now
	getDB = facade.GetSneatDB
)

// RegisterHandler registers an extension for the member-removal hook. It is
// meant to be called once per extension at start-up, by the composition root.
// It panics on an empty extension ID, a nil handler or a second registration
// for the same extension. The returned function unregisters the handler; it
// exists for tests.
func RegisterHandler(extID coretypes.ExtID, handler Handler) (unregister func()) {
	if strings.TrimSpace(string(extID)) == "" {
		panic("memberremoval4contactus.RegisterHandler: extension ID is required")
	}
	if handler == nil {
		panic("memberremoval4contactus.RegisterHandler: handler is required")
	}
	mu.Lock()
	defer mu.Unlock()
	if _, exists := handlers[extID]; exists {
		panic(fmt.Sprintf("memberremoval4contactus.RegisterHandler: extension %q is already registered", extID))
	}
	handlers[extID] = handler
	return func() {
		mu.Lock()
		defer mu.Unlock()
		delete(handlers, extID)
	}
}

// InitDelays registers the hook's delayed function. Contactus's
// extension.RegisterDelays wiring calls it through delays4contactus.
func InitDelays(mustRegisterFunc func(key string, i any) delaying.Delayer) {
	d := mustRegisterFunc(delayedFuncKey, deliver)
	mu.Lock()
	defer mu.Unlock()
	delayer = d
}

// Enqueue queues one delayed task per registered extension for a departure.
// Call it inside the transaction that commits the departure, before the
// commit: an enqueue error must fail that transaction, so a departure is
// never committed without its tasks. It enqueues nothing when no extension is
// registered.
func Enqueue(ctx context.Context, departure Departure) error {
	if err := departure.validate(); err != nil {
		return fmt.Errorf("invalid member departure: %w", err)
	}
	mu.RLock()
	extIDs := make([]string, 0, len(handlers))
	for extID := range handlers {
		extIDs = append(extIDs, string(extID))
	}
	d := delayer
	mu.RUnlock()
	if len(extIDs) == 0 {
		return nil
	}
	if d == nil {
		return errors.New("member-removal hook has registered extensions but its delayer is not initialized")
	}
	sort.Strings(extIDs)
	changedAt := now().UTC().Format(time.RFC3339Nano)
	for _, extID := range extIDs {
		if err := d.EnqueueWork(ctx, delaying.With(Queue, taskPath, Delay),
			extID, string(departure.SpaceID), departure.ContactID, departure.UserID, departure.ProofEventID, changedAt,
		); err != nil {
			return fmt.Errorf("failed to enqueue member-removal task for extension %q: %w", extID, err)
		}
	}
	return nil
}

func (d Departure) validate() error {
	if err := coretypes.ValidateSpaceID(d.SpaceID); err != nil {
		return err
	}
	if strings.TrimSpace(d.ContactID) == "" {
		return errors.New("contact ID is required")
	}
	if strings.TrimSpace(d.UserID) == "" {
		return errors.New("user ID is required")
	}
	return nil
}

// deliver is the delayed function. Its arguments are strings so they survive
// any task serialisation unchanged.
//
// A malformed payload can never become valid, so it is logged and dropped. An
// unregistered extension, a read failure or a handler error returns an error,
// so the task is retried.
func deliver(ctx context.Context, extID, spaceID, contactID, userID, proofEventID, changedAt string) error {
	removal := MemberRemoval{SpaceID: coretypes.SpaceID(spaceID), UserID: userID, ContactID: contactID}
	var err error
	if removal.ChangedAt, err = time.Parse(time.RFC3339Nano, changedAt); err != nil {
		logus.Errorf(ctx, "member-removal task dropped: invalid change time %q: %v", changedAt, err)
		return nil
	}
	if err = (Departure{SpaceID: removal.SpaceID, ContactID: contactID, UserID: userID}).validate(); err != nil {
		logus.Errorf(ctx, "member-removal task dropped: %v", err)
		return nil
	}
	mu.RLock()
	handler := handlers[coretypes.ExtID(extID)]
	mu.RUnlock()
	if handler == nil {
		return fmt.Errorf("no member-removal handler is registered for extension %q", extID)
	}
	committed, err := departureCommitted(ctx, removal, proofEventID)
	if err != nil {
		return fmt.Errorf("failed to check that the member removal committed: %w", err)
	}
	if !committed {
		logus.Infof(ctx, "member-removal task for extension %q: the change of user %q in space %q at %s did not commit; nothing to do",
			extID, userID, spaceID, changedAt)
		return nil
	}
	if err = handler(ctx, removal); err != nil {
		return fmt.Errorf("member-removal handler of extension %q failed: %w", extID, err)
	}
	return nil
}

// departureCommitted reports whether the removing transaction committed.
func departureCommitted(ctx context.Context, removal MemberRemoval, proofEventID string) (bool, error) {
	db, err := getDB(ctx)
	if err != nil {
		return false, err
	}
	if proofEventID != "" {
		event := new(contract4contactus.ContactAuthorityEvent)
		eventRecord := record.NewRecordWithData(AuthorityEventKey(removal.SpaceID, proofEventID), event)
		if err = db.Get(ctx, eventRecord); err != nil {
			if record.IsNotFound(err) {
				return false, nil
			}
			return false, err
		}
		// The event is the departing contact's, and through it the user is no
		// longer an active member.
		stillMember := event.UserID == removal.UserID && event.Member && event.Status == string(dbmodels.StatusActive)
		return event.ContactID == removal.ContactID && !stillMember, nil
	}
	space := dbo4spaceus.NewSpaceEntry(removal.SpaceID)
	if err = db.Get(ctx, space.Record); err != nil {
		if record.IsNotFound(err) {
			return true, nil // the Space is gone, so is the user's membership
		}
		return false, err
	}
	return !slices.Contains(space.Data.UserIDs, removal.UserID), nil
}

// AuthorityEventKey is the key of a contact authority event, by ID. It is the
// key contract4contactus's dal4contactus.NewAuthorityEventRecord builds.
func AuthorityEventKey(spaceID coretypes.SpaceID, eventID string) *record.Key {
	parent := coretypes.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID)
	return record.NewKeyWithParentAndID(parent, contract4contactus.AuthorityEventsCollection, eventID)
}
