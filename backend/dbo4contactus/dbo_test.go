package dbo4contactus

import (
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/linkage/dbo4linkage"
	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/briefs4contactus"
	"github.com/strongo/strongoapp/with"
)

func TestInviteToContactBrief(t *testing.T) {
	// Missing CreatedByUserID
	i1 := InviteToContactBrief{}
	if err := i1.Validate(); err == nil {
		t.Fatal("expected error for missing CreatedByUserID")
	}

	// Missing CreatedTime
	i2 := InviteToContactBrief{CreatedByUserID: "u1"}
	if err := i2.Validate(); err == nil {
		t.Fatal("expected error for missing CreatedTime")
	}

	// Valid
	now := time.Now()
	i3 := InviteToContactBrief{CreatedByUserID: "u1", CreatedTime: now, Channel: dbo4invitus.InviteChannel("email")}
	if err := i3.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// WithInvitesToContactBriefs
	w := &WithInvitesToContactBriefs{}
	if err := w.Validate(); err != nil {
		t.Fatalf("empty invites should be valid: %v", err)
	}

	// Add when Invites == nil
	u1 := w.AddInviteBrief("inv1", "u1", dbo4invitus.InviteChannel("email"), now)
	if len(u1.FieldPath()) == 0 {
		t.Fatal("expected update with field path")
	}
	if len(w.Invites) != 1 {
		t.Fatalf("expected 1 invite, got %d", len(w.Invites))
	}

	// Add when Invites != nil
	_ = w.AddInviteBrief("inv2", "u2", dbo4invitus.InviteChannel("sms"), now)
	if len(w.Invites) != 2 {
		t.Fatalf("expected 2 invites, got %d", len(w.Invites))
	}

	// Get existing
	id, got := w.GetInviteBriefByChannelAndInviterUserID(dbo4invitus.InviteChannel("email"), "u1")
	if id != "inv1" || got == nil || got.CreatedByUserID != "u1" {
		t.Fatalf("unexpected invite: id=%s, got=%+v", id, got)
	}

	// Get not found
	id, got = w.GetInviteBriefByChannelAndInviterUserID(dbo4invitus.InviteChannel("sms"), "u1")
	if id != "" || got != nil {
		t.Fatalf("expected nil for non-matching invite")
	}

	// Delete
	uDel := w.DeleteInviteBrief("inv1")
	if len(uDel.FieldPath()) == 0 {
		t.Fatal("expected delete update with field path")
	}
	if _, ok := w.Invites["inv1"]; ok {
		t.Fatal("expected inv1 to be deleted")
	}

	// Validate error in map
	w.Invites["bad"] = InviteToContactBrief{}
	if err := w.Validate(); err == nil {
		t.Fatal("expected validate error on bad invite in map")
	}
}

func TestContactRefSameSpace(t *testing.T) {
	ref := NewContactRefSameSpace("c1")
	if ref.ItemID != "c1" {
		t.Fatalf("unexpected item ID: %s", ref.ItemID)
	}
}

func TestContactusSpaceDbo(t *testing.T) {
	s := &ContactusSpaceDbo{}
	if err := s.Validate(); err != nil {
		t.Fatalf("unexpected error for empty space dbo: %v", err)
	}
}

func TestContactusUserDbo(t *testing.T) {
	u := &ContactusUserDbo{}
	if err := u.Validate(); err != nil {
		t.Fatalf("unexpected error for empty user dbo: %v", err)
	}

	// Invalid WithRelated
	u.WithRelated.Related = dbo4linkage.RelatedModules{
		"": dbo4linkage.RelatedCollections{},
	}
	if err := u.Validate(); err == nil {
		t.Fatal("expected error for invalid related module")
	}
}

func TestContactDboValidate(t *testing.T) {
	now := time.Now()

	// Valid ContactDbo
	valid := func() ContactDbo {
		c := ContactDbo{}
		c.Status = "active"
		c.Type = briefs4contactus.ContactTypeCompany
		c.Title = "Acme Corp"
		c.CountryID = "IE"
		c.CreatedAt = now
		c.CreatedBy = "u1"
		c.RelatedIDs = []string{dbo4linkage.NoRelatedID}
		return c
	}

	c := valid()
	if err := c.Validate(); err != nil {
		t.Fatalf("expected valid: %v", err)
	}

	// 1. ContactBase invalid
	c = valid()
	c.Status = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error on ContactBase")
	}

	// 2. CreatedFields invalid
	c = valid()
	c.CreatedBy = ""
	if err := c.Validate(); err == nil {
		t.Fatal("expected error on CreatedFields")
	}

	// 3. TagsField invalid
	c = valid()
	c.Tags = []string{""}
	if err := c.Validate(); err == nil {
		t.Fatal("expected error on TagsField")
	}

	// 5. WithInvitesToContactBriefs invalid
	c = valid()
	c.Invites = map[string]InviteToContactBrief{"inv": {}}
	if err := c.Validate(); err == nil {
		t.Fatal("expected error on WithInvitesToContactBriefs")
	}

	// 6. WithRelatedAndIDs invalid
	c = valid()
	c.RelatedIDs = []string{""}
	if err := c.Validate(); err == nil {
		t.Fatal("expected error on WithRelatedAndIDs")
	}

	// 7. CommChannelFields invalid
	c = valid()
	c.Emails = map[string]*with.CommunicationChannelProps{"": {}}
	if err := c.Validate(); err == nil {
		t.Fatal("expected error on CommChannelFields")
	}
}
