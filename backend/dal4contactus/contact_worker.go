package dal4contactus

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/facade"
)

type ContactWorkerParams struct {
	*ContactusSpaceWorkerParams
	Contact        ContactEntry
	ContactUpdates []update.Update
	// InitializeAuthority is set only after a native membership writer has
	// authorized legacy enrollment. Profile edits never initialize authority.
	InitializeAuthority bool
	MembershipChanged   bool
	authorityBefore     *contract4contactus.ContactAuthorityState
	departedUserIDs     []string
}

// AddDepartedUser declares that userID loses access to the Space through this
// contact in the current transaction, so the member-removal hook is enqueued
// for them even if the contact record does not name them or does not exist.
func (v *ContactWorkerParams) AddDepartedUser(userID string) {
	v.departedUserIDs = append(v.departedUserIDs, userID)
}

func (v *ContactWorkerParams) authority() contract4contactus.ContactAuthorityState {
	return NewContactAuthorityState(v.Contact.Data.ContactBase)
}
func (v *ContactWorkerParams) GetRecords(ctx context.Context, tx dal.ReadSession, records ...record.Record) error {
	if err := v.ContactusSpaceWorkerParams.GetRecords(ctx, tx, append(records, v.Contact.Record)...); err != nil {
		return err
	}
	if v.authorityBefore == nil && v.Contact.Record.Exists() {
		before := v.authority()
		v.authorityBefore = &before
	}
	return nil
}

func NewContactWorkerParams(moduleParams *ContactusSpaceWorkerParams, contactID string) *ContactWorkerParams {
	return &ContactWorkerParams{
		ContactusSpaceWorkerParams: moduleParams,
		Contact:                    NewContactEntry(moduleParams.Space.ID, contactID),
	}
}

type ContactWorker = func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ContactWorkerParams) (err error)

func RunContactWorker(
	ctx facade.ContextWithUser,
	request dto4contactus.ContactRequest,
	worker ContactWorker,
) error {
	contactWorker := func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, moduleWorkerParams *ContactusSpaceWorkerParams) (err error) {
		params := NewContactWorkerParams(moduleWorkerParams, request.ContactID)
		if err = worker(ctx, tx, params); err != nil {
			return err
		}
		if err = applyContactUpdates(ctx, tx, params); err != nil {
			return err
		}
		return err
	}
	return RunContactusSpaceWorker(ctx, request.SpaceRequest, contactWorker)
}

func applyContactUpdates(ctx context.Context, tx dal.ReadwriteTransaction, params *ContactWorkerParams) (err error) {
	authorityChanged := false
	if params.Contact.Record.Exists() && (params.InitializeAuthority || params.MembershipChanged || (params.authorityBefore != nil && *params.authorityBefore != params.authority())) {
		params.Contact.Data.RotateAuthorityGenerations()
		authorityChanged = true
		params.ContactUpdates = append(params.ContactUpdates,
			update.ByFieldName("membershipGeneration", params.Contact.Data.MembershipGeneration),
			update.ByFieldName("bindingGeneration", params.Contact.Data.BindingGeneration))
	}
	if len(params.ContactUpdates) > 0 {
		if err = tx.Update(ctx, params.Contact.Record.Key(), params.ContactUpdates); err != nil {
			return err
		}
		if authorityChanged {
			if err = recordContactAuthorityTransition(ctx, tx, params.Space.ID, params.Contact.ID, params.authorityBefore, params.Contact.Data.ContactBase, params.Started, params.departedUserIDs); err != nil {
				return err
			}
			params.departedUserIDs = nil
		}
		params.ContactUpdates = nil
		params.InitializeAuthority = false
		params.MembershipChanged = false
		current := params.authority()
		params.authorityBefore = &current
	}
	if len(params.departedUserIDs) > 0 {
		// No authority event was written (there is no contact record), so the
		// hook checks the Space's user list instead of an event.
		if err = enqueueMemberRemovals(ctx, params.Space.ID, params.Contact.ID, departedUserIDs(nil, contract4contactus.ContactAuthorityState{}, params.departedUserIDs), ""); err != nil {
			return err
		}
		params.departedUserIDs = nil
	}
	return err
}

// FlushContactUpdates persists a native contact worker's queued changes once.
// The outer RunContactWorker flush is then a no-op, including authority epochs.
func FlushContactUpdates(ctx context.Context, tx dal.ReadwriteTransaction, params *ContactWorkerParams) error {
	return applyContactUpdates(ctx, tx, params)
}
