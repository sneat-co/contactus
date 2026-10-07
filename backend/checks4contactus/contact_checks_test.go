package checks4contactus

import (
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
)

func TestIsSpaceMember(t *testing.T) {
	if IsSpaceMember(nil) {
		t.Fatal("expected false for nil")
	}
	if IsSpaceMember([]string{"admin"}) {
		t.Fatal("expected false for admin only")
	}
	if !IsSpaceMember([]string{"admin", const4contactus.SpaceMemberRoleMember}) {
		t.Fatal("expected true when member role is present")
	}
}
