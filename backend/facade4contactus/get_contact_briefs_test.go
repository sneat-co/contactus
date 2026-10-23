package facade4contactus

import (
	"strings"
	"testing"

	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
)

func TestGetContactBriefs_memberCanReadContacts(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "c1")

	contacts, err := GetContactBriefs(userCtx(ctx, testUserID), dto4spaceus.SpaceRequest{SpaceID: testSpaceID})
	if err != nil {
		t.Fatalf("GetContactBriefs() unexpected error: %v", err)
	}
	if _, ok := contacts["c1"]; !ok {
		t.Errorf("GetContactBriefs() returned contacts without 'c1': %v", contacts)
	}
}

func TestGetContactBriefs_nonMemberIsRejected(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testUserID)
	seedActiveContact(t, db, "c1")
	_ = db

	_, err := GetContactBriefs(userCtx(ctx, "non-member"), dto4spaceus.SpaceRequest{SpaceID: testSpaceID})
	if err == nil {
		t.Fatal("GetContactBriefs() expected error for non-member, got nil")
	}
	if !strings.Contains(err.Error(), "not a member") {
		t.Errorf("GetContactBriefs() error = %q, want it to mention 'not a member'", err.Error())
	}
}

func TestGetContactBriefs_invalidRequest(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testUserID)
	_, err := GetContactBriefs(userCtx(ctx, testUserID), dto4spaceus.SpaceRequest{})
	if err == nil {
		t.Fatal("GetContactBriefs() expected error for invalid request, got nil")
	}
}
