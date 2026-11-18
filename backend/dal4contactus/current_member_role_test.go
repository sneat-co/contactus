package dal4contactus

import (
	"context"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/contactus/backend/dbo4contactus"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
	"github.com/stretchr/testify/require"
)

func TestRequireCurrentMemberRole(t *testing.T) {
	const role = "case_reviewer"
	const epoch = "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
	for _, name := range []string{"granted", "missing_user_role", "missing_module_role", "missing_contact_role",
		"duplicate_role", "ended", "not_member", "archived_brief", "two_contacts", "different_epoch",
		"empty_expected_epoch", "empty_stored_epoch", "invalid_expected_epoch", "wrong_role", "empty_role"} {
		t.Run(name, func(t *testing.T) {
			db := sneatcoretesting.NewMemoryDB()
			seed := newAuthoritySeed(t, authoritySpaceID, authorityUserID, authorityContactID)
			wantEpoch, wantRole := epoch, role
			seed.space.Data.LifecycleEpoch = epoch
			user := seed.user.Data.Spaces[string(authoritySpaceID)]
			directory := seed.module.Data.Contacts[authorityContactID]
			user.Roles = []string{"member", role}
			directory.Roles = []string{role, "member"}
			seed.contact.Data.Roles = []string{"member", role}
			switch name {
			case "missing_user_role":
				user.Roles = []string{"member"}
			case "missing_module_role":
				directory.Roles = []string{"member"}
			case "missing_contact_role":
				seed.contact.Data.Roles = []string{"member"}
			case "ended":
				seed.contact.Data.Roles = append(seed.contact.Data.Roles, "ex-member")
			case "not_member":
				seed.user.Data.Spaces = nil
				seed.user.Data.SpaceIDs = nil
				seed.space.Data.UserIDs = nil
				directory.Roles = []string{role}
				seed.contact.Data.Roles = []string{role}
			case "archived_brief":
				user.Status = dbmodels.StatusArchived
			case "different_epoch":
				seed.space.Data.LifecycleEpoch = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			case "empty_stored_epoch":
				seed.space.Data.LifecycleEpoch = ""
			case "empty_expected_epoch":
				wantEpoch = ""
			case "invalid_expected_epoch":
				wantEpoch = "not-an-epoch"
			case "wrong_role":
				wantRole = "Case_Reviewer"
			case "empty_role":
				wantRole = ""
			}
			seed.insert(t, db)
			if name == "two_contacts" {
				dupe := NewContactEntry(authoritySpaceID, "other_contact")
				*dupe.Data = *seed.contact.Data
				require.NoError(t, db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Insert(ctx, dupe.Record) }))
			}
			err := db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
				if name == "duplicate_role" {
					// A corrupt existing snapshot can outlive the current write-time validator.
					return RequireCurrentMemberRole(ctx, duplicateRoleSnapshot{tx, role}, authoritySpaceID, wantEpoch, authorityUserID, wantRole)
				}
				return RequireCurrentMemberRole(ctx, tx, authoritySpaceID, wantEpoch, authorityUserID, wantRole)
			})
			if name == "granted" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrMemberRoomAuthorityDenied)
			}
		})
	}
}

type duplicateRoleSnapshot struct {
	dal.ReadTransaction
	role string
}

func (s duplicateRoleSnapshot) GetMulti(ctx context.Context, records []record.Record) error {
	err := s.ReadTransaction.GetMulti(ctx, records)
	if err != nil {
		return err
	}
	brief := records[2].Data().(*dbo4contactus.ContactusSpaceDbo).Contacts[authorityContactID]
	brief.Roles = append(brief.Roles, s.role)
	return nil
}
