// Copyright 2026 Sneat.app

package facade4contactus

import (
	"context"
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/contactus/backend/dal4contactus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-ext-contracts/media/models4media"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// ContactAvatarTargetAdapter is the Contactus implementation of the shared
// media target-adapter contract. The method signatures deliberately match
// facade4media.TargetAdapter without importing the media service, so Contactus
// remains the owner of its contact records and the media service remains the
// owner of MediaAsset and MediaLink lifecycle.
//
// Current is the adapter's read phase. Set is its write-only phase: it never
// reads after a write, which keeps it valid in DALgo's Firestore transactions.
type ContactAvatarTargetAdapter struct{}

// Current returns the space-contact avatar forward reference, if one exists.
func (ContactAvatarTargetAdapter) Current(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	target models4media.Target,
	role string,
) (*models4media.Ref, error) {
	spaceID, err := validateContactAvatarTarget(target, role)
	if err != nil {
		return nil, err
	}

	// Use a narrow read projection until the Contactus contract release that
	// carries AvatarMedia is selected by this module. The persisted field is the
	// shared models4media.Ref forward reference; it is never a Contactus-owned
	// media copy.
	projection := &contactAvatarMediaProjection{}
	contactRecord := record.NewRecordWithData(dal4contactus.NewContactKey(spaceID, target.ID), projection)
	if err = tx.Get(ctx, contactRecord); err != nil {
		return nil, fmt.Errorf("get contact avatar target: %w", err)
	}
	return projection.AvatarMedia, nil
}

// Set projects a shared media reference onto both Contactus read models. It
// updates only leaf fields so it cannot overwrite unrelated contact or brief
// data, and it performs no reads after either write.
func (ContactAvatarTargetAdapter) Set(
	ctx context.Context,
	tx dal.ReadwriteTransaction,
	target models4media.Target,
	role string,
	ref *models4media.Ref,
) error {
	spaceID, err := validateContactAvatarTarget(target, role)
	if err != nil {
		return err
	}
	if ref != nil {
		if err = ref.Validate(); err != nil {
			return fmt.Errorf("validate contact avatar media ref: %w", err)
		}
	}

	contactKey := dal4contactus.NewContactKey(spaceID, target.ID)
	if err = tx.Update(ctx, contactKey, []update.Update{
		update.ByFieldName("avatarMedia", ref),
	}); err != nil {
		return fmt.Errorf("set contact avatar media ref: %w", err)
	}

	moduleKey := dbo4spaceus.NewSpaceModuleKey(spaceID, const4contactus.ExtensionID)
	if err = tx.Update(ctx, moduleKey, []update.Update{
		update.ByFieldPath(contactBriefFieldPath(target.ID, "avatarMedia"), ref),
	}); err != nil {
		return fmt.Errorf("set contact avatar brief ref: %w", err)
	}
	return nil
}

type contactAvatarMediaProjection struct {
	AvatarMedia *models4media.Ref `json:"avatarMedia,omitempty" firestore:"avatarMedia,omitempty"`
}

func validateContactAvatarTarget(target models4media.Target, role string) (spaceID coretypes.SpaceID, err error) {
	if err = target.Validate(); err != nil {
		return "", fmt.Errorf("validate contact media target: %w", err)
	}
	if target.Scope != models4media.TargetScopeSpace || target.Type != "contact" || target.ParentID != "" {
		return "", fmt.Errorf("contact avatar requires a space-scoped contact target")
	}
	if role != "avatar" {
		return "", fmt.Errorf("contact target does not support media role %q", role)
	}
	return coretypes.SpaceID(target.SpaceID), nil
}
