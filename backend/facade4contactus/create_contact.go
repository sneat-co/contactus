package facade4contactus

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-core-modules/linkage/facade4linkage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contract4contactus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/strongo/logus"
	"github.com/strongo/strongoapp/person"
)

var ErrContactWithSameAccountKeyAlreadyExists = errors.New("contact with the same account key already exists")

// CreateContact creates space contact
func CreateContact(
	ctx facade.ContextWithUser,
	userCanBeNonSpaceMember bool,
	request dto4contactus.CreateContactRequest,
) (
	contact dal4contactus.ContactEntry,
	err error,
) {
	// De-normalize & sanitize request if required
	if request.Type == briefs4contactus.ContactTypePerson && request.Person != nil {
		if request.Person.Joined {
			request.Person.Joined = false
		}
		if request.Person.Type == "" {
			request.Person.Type = request.Type
		}
		if request.Person.Gender == "" {
			request.Person.Gender = dbmodels.GenderUnknown
		}
		if request.Person.AgeGroup == "" {
			request.Person.AgeGroup = dbmodels.AgeGroupUnknown
		}
	}

	if err = request.Validate(); err != nil {
		return contact, fmt.Errorf("invalid CreateContactRequest: %w", err)
	}

	err = dal4spaceus.CreateSpaceItem(ctx, request.SpaceRequest, const4contactus.ExtensionID, new(dbo4contactus.ContactusSpaceDbo),
		dal4contactus.FreshContactusRecordPerAttempt(func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4contactus.ContactusSpaceWorkerParams) (err error) {
			if contact, err = CreateContactTx(ctx, tx, userCanBeNonSpaceMember, request, params); err != nil {
				return fmt.Errorf("failed in CreateContactTx(): %w", err)
			}
			logus.Debugf(ctx, "Created contact: %s", contact.Key.String())
			return err
		}),
	)
	if err != nil {
		err = fmt.Errorf("failed in dal4spaceus.CreateSpaceItem(): %w", err)
		return
	}
	return
}

func CreateContactTx(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	userCanBeNonSpaceMember bool,
	request dto4contactus.CreateContactRequest,
	params *dal4spaceus.ModuleSpaceWorkerParams[*dbo4contactus.ContactusSpaceDbo],
) (
	contact dal4contactus.ContactEntry,
	err error,
) {
	if err = request.Validate(); err != nil {
		return
	}
	if err = params.GetRecords(ctx, tx); err != nil {
		return
	}
	if err = dal4contactus.ValidateCallerBindings(ctx, tx, params.Space.ID, params.SpaceModuleEntry.Data, params.UserID()); err != nil {
		return contact, err
	}
	userID := params.UserID()
	now := params.Started
	// The caller is resolved the one way every gate resolves one
	// (callerContact -> authority4contactus.ResolveCaller, invariant 6 of user_binding.go).
	// A caller whose brief holds excluded or ex-member (old data: still listed
	// in space.userIDs) creates nothing, whatever userCanBeNonSpaceMember says
	// (Fable review round 5, blocker 2).
	caller := callerContact(params.SpaceModuleEntry.Data, userID)
	userContactID := caller.ContactID()
	if caller.Ended() {
		return contact, fmt.Errorf("%w: the caller's membership of the space has ended", facade.ErrForbidden)
	}
	if !userCanBeNonSpaceMember && !caller.IsMember() {
		err = errors.New("user is not a member of the space")
		return
	}

	// CreateContactRequest embeds with.RolesField, i.e. a "roles" JSON array
	// decoded verbatim from the caller's body, whose own Validate() checks only
	// uniqueness and non-blankness. Those roles are assigned to the contact
	// below and registered in the space module brief, so they land in
	// contacts.<id>.roles -- the same field facade4invitus reads back as the
	// caller's authority when it caps what an invite may grant.
	//
	// Gating updateContactRoles alone therefore left the cap's input writable
	// through this route and through create_member, which funnels here: an
	// ordinary member could mint a fresh contact carrying "owner" and then
	// claim an invite onto it. Same shared policy, same table, no second copy.
	//
	// The new contact is the caller's own when it is bound to the caller's
	// uid, so the self-elevation rule applies to it exactly as it does on
	// update_contact (targetIsCaller).
	//
	// request.person's whole ContactBase is copied onto the contact below, so
	// person.roles and person.userID are caller-supplied too. person.roles
	// passes the same gate. person.userID binds the contact -- and its brief,
	// which every gate resolves callers through (callerContact) and
	// the invite-claim re-check reads -- to a user: a second brief bound to
	// the caller carrying owner made them owner in a random share of
	// requests, and one bound to the owner disarmed the owner the same way.
	// So a contact may be bound only to the caller, or by a membership
	// manager (the authority ensure_space_member then requires anyway), and
	// only to a user no other contact of the Space is bound to -- the caller
	// included (refuseSecondUserBinding).
	var personRoles []string
	var bindUserID string
	if request.Person != nil {
		personRoles, bindUserID = request.Person.Roles, request.Person.UserID
	}
	if err = facade4invitus.ValidateSpaceMemberRoleWrite(
		caller.Roles(), bindUserID != "" && bindUserID == userID, append(slices.Clone(request.Roles), personRoles...), nil); err != nil {
		return contact, err
	}
	if bindUserID != "" && bindUserID != userID && !caller.CanManage() {
		return contact, fmt.Errorf("%w: only a space membership manager may create a contact bound to another user",
			facade.ErrForbidden)
	}
	if err = refuseSecondUserBinding(params.SpaceModuleEntry.Data, "", bindUserID); err != nil {
		return contact, err
	}
	if len(request.Accounts) > 0 {
		spaceContactusModuleKey := dbo4spaceus.NewSpaceModuleKey(params.Space.ID, const4contactus.ExtensionID)
		recordMaker := func() record.Record {
			return record.NewRecordWithData(record.NewIncompleteKey(const4contactus.ContactsCollection, reflect.String, spaceContactusModuleKey), new(dbo4contactus.ContactDbo))
		}
		query := dal.
			From(dal.NewCollectionRef(const4contactus.ContactsCollection, "c", spaceContactusModuleKey)).
			NewQuery().
			WhereInArrayField("accounts", request.Accounts[0]).
			Limit(1).
			SelectIntoRecord(recordMaker)

		var contactRecords []record.Record
		if contactRecords, err = dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx); err != nil {
			err = fmt.Errorf("failed to load contacts records by account ID: %w", err)
			return
		}
		if len(contactRecords) > 0 { // TODO: Handle gracefully?
			err = fmt.Errorf("%w: %s", ErrContactWithSameAccountKeyAlreadyExists, request.Accounts[0])
			return
		}
	}
	// The parent contact (if any) must be read here, before the AgeGroup
	// promotion below writes to the current user's own contact record.
	// Firestore transactions reject a read that happens after a write, and
	// this read used to run after that write whenever a Spouse/Child related
	// item promoted an unknown AgeGroup to adult in the same request that
	// also carried a ParentContactID — reachable through this facade's public
	// HTTP endpoint (httpPostCreateContact JSON-decodes the request body
	// directly into CreateContactRequest with no validation preventing the
	// combination), even though no shipped frontend flow currently combines
	// them. Every read for this transaction must complete before any write.
	parentContactID := request.ParentContactID

	var parent dal4contactus.ContactEntry
	if parentContactID != "" {
		parent = dal4contactus.NewContactEntry(request.SpaceID, parentContactID)
		if err = tx.Get(ctx, parent.Record); err != nil {
			return contact, fmt.Errorf("failed to get parent contact with ContactID=[%s]: %w", parentContactID, err)
		}
	}

	if request.Related != nil {
		relatedByCollection := request.Related[string(const4contactus.ExtensionID)]
		if relatedByCollection != nil {
			relatedItems := relatedByCollection[const4contactus.ContactsCollection]
			if len(relatedItems) > 0 {
				var isRelatedByUserID bool
				// The caller's own brief, for its age group only: the caller's
				// authority is read through caller (invariant 6).
				userContactBrief := params.SpaceModuleEntry.Data.GetContactBriefByContactID(userContactID)
				for _, relatedItem := range relatedItems {
					if _, isRelatedByUserID = relatedItems[userContactID]; !isRelatedByUserID {
						if userContactBrief == nil {
							return contact, fmt.Errorf("contact with ContactID=[%s] is not found", userContactID)
						}
					}
					switch userContactBrief.AgeGroup {
					case "", dbmodels.AgeGroupUnknown:
						for relatedAs := range relatedItem.RolesOfItem {
							switch relatedAs {
							case dbmodels.RelationshipSpouse, dbmodels.RelationshipChild:
								userContactBrief.AgeGroup = dbmodels.AgeGroupAdult
								userContactKey := dal4contactus.NewContactKey(request.SpaceID, userContactID)
								if err = tx.Update(ctx, userContactKey, []update.Update{
									update.ByFieldName("ageGroup", userContactBrief.AgeGroup),
								}); err != nil {
									err = fmt.Errorf("failed to update member record: %w", err)
									return
								}
							}
						}
					}
				}
			}
		}
	}

	contactDbo := new(dbo4contactus.ContactDbo)
	contactDbo.CreatedAt = now
	contactDbo.CreatedBy = userID
	contactDbo.Status = "active"
	contactDbo.ParentID = parentContactID
	contactDbo.EmailsField = request.EmailsField
	contactDbo.PhonesField = request.PhonesField
	if request.Person != nil {
		contactDbo.ContactBase = request.Person.ContactBase
		contactDbo.Type = briefs4contactus.ContactTypePerson
	} else if request.Company != nil {
		contactDbo.Type = briefs4contactus.ContactTypeCompany
		contactDbo.Title = request.Company.Title
		contactDbo.CountryID = request.Company.CountryID
		contactDbo.VATNumber = request.Company.VATNumber
		contactDbo.Address = request.Company.Address
	} else if request.Location != nil {
		contactDbo.Type = briefs4contactus.ContactTypeLocation
		contactDbo.Title = request.Location.Title
		contactDbo.Address = &request.Location.Address
	} else if request.Basic != nil {
		contactDbo.Type = request.Type
		contactDbo.Title = request.Basic.Title
	}
	// Both copies of a new contact's roles (the document, and its brief, which
	// AddContact below builds from the document's ContactBrief) are a NEW copy
	// built by the one role-write primitive from the roles the request grants
	// -- person.roles, then request.roles -- both gated above.
	contactDbo.Roles = roleWrite{grant: append(slices.Clone(personRoles), request.Roles...)}.fresh(documentCopy, nil, nil)
	if contactDbo.Address != nil {
		contactDbo.CountryID = contactDbo.Address.CountryID
	}
	if len(request.Accounts) > 0 {
		contactDbo.Accounts = request.Accounts
	}
	contactDbo.ShortTitle = contactDbo.Title
	if contactDbo.Names != nil {
		contactDbo.ShortTitle = contactDbo.DetermineShortTitle(contactDbo.Title, params.SpaceModuleEntry.Data.Contacts)
	}
	var contactID string
	if request.ContactID == "" {
		contactIDs := params.SpaceModuleEntry.Data.ContactIDs()
		if contactID, err = person.GenerateIDFromNameOrRandom(contactDbo.Names, contactIDs); err != nil {
			return contact, fmt.Errorf("failed to generate contact ContactID: %w", err)
		}
	} else {
		contactID = request.ContactID
	}
	if contactDbo.CountryID == "" && params.Space.Data.CountryID != "" && params.Space.Data.Type == coretypes.SpaceTypeFamily {
		contactDbo.CountryID = params.Space.Data.CountryID
	}
	// AddContact returns a field-path update scoped to just this new contact's
	// key (contacts.<contactID>). Capture and use it -- do NOT rebuild
	// const4contactus.ContactsField (the whole "contacts" map) from
	// params.SpaceModuleEntry.Data.Contacts: that in-memory map is a decode of
	// the module record into dbo4contactus.ContactusSpaceDbo, so it silently
	// drops any field an extension wrote into another contact's brief by field
	// path (that field isn't modeled on briefs4contactus.ContactBrief). A
	// whole-map write would re-serialize the map from that lossy snapshot and
	// erase such fields for every existing contact, on every single contact
	// creation -- see TestCreateContact_PreservesOtherContactsExtensionOwnedBriefFields
	// and TestCreateContact_ConcurrentBriefUpdateNotClobbered.
	addContactUpdate := params.SpaceModuleEntry.Data.AddContact(contactID, &contactDbo.ContactBrief)
	if params.SpaceModuleEntry.Record.Exists() {
		if err = tx.Update(ctx, params.SpaceModuleEntry.Key, []update.Update{addContactUpdate}); err != nil {
			return contact, fmt.Errorf("failed to update space contact briefs: %w", err)
		}
	} else {
		if err = tx.Insert(ctx, params.SpaceModuleEntry.Record); err != nil {
			return contact, fmt.Errorf("faield to insert space contacts brief record: %w", err)
		}
	}

	//params.SpaceUpdates = append(params.SpaceUpdates, params.SpaceID.Data.UpdateNumberOf(const4contactus.ContactsField, len(params.SpaceModuleEntry.Data.Contacts)))

	if len(request.Related) > 0 {
		// B': `related` is decoded verbatim from the caller's body, and its keys
		// may carry an "@{spaceID}" suffix (Decision 0002) naming ANY Space. Left
		// ungated, a caller could assert a relationship into an arbitrary contact
		// in an organisation it holds no authority in -- a phantom roster entry
		// today, and a self-service grant once a Window is derived from such a
		// link. The guard lives in linkage and is provenance-scoped: it refuses
		// CALLER-supplied foreign refs while leaving the storage layer free for a
		// future server-side link flow that holds authority in both Spaces.
		if err = facade4linkage.ValidateCallerSuppliedRelatedRefs(params.Space.ID, request.Related); err != nil {
			return contact, err
		}
		if err = facade4linkage.UpdateRelationshipsInRelatedItems(
			now, userID, params.Space.ID, &contactDbo.WithRelatedAndIDs, request.Related,
		); err != nil {
			err = fmt.Errorf("failed to update relationships in related items: %w", err)
			return
		}
	}

	// A contact with no related items must carry the "no relations" sentinel
	// relatedIDs=['-'] (see dbo4linkage.ValidateRelatedAndRelatedIDs). The
	// new-contact form can create relationship-less contacts, so default it here
	// when no relationship was supplied; otherwise Validate() rejects the record.
	if len(contactDbo.Related) == 0 && len(contactDbo.RelatedIDs) == 0 {
		contactDbo.RelatedIDs = []string{dbo4linkage.NoRelatedID}
	}

	// Server-generated epochs overwrite any client-supplied ContactBase fields.
	contactDbo.RotateAuthorityGenerations()
	contact = dal4contactus.NewContactEntryWithData(request.SpaceID, contactID, contactDbo)

	if err = contact.Data.Validate(); err != nil {
		return contact, fmt.Errorf("contact record is not valid: %w", err)
	}
	if err = tx.Insert(ctx, contact.Record); err != nil {
		return contact, fmt.Errorf("failed to insert contact record: %w", err)
	}
	if err = dal4contactus.InsertContactAuthorityEvent(ctx, tx, request.SpaceID, contact.ID, contact.Data.ContactBase, params.Started, contract4contactus.ContactAuthorityTransitionCreation); err != nil {
		return contact, err
	}
	if parent.ID != "" {
		if err = updateParentContact(ctx, tx, request.SpaceID, contact, parent); err != nil {
			return contact, fmt.Errorf("failed to update parent contact: %w", err)
		}
	}
	return contact, err
}
