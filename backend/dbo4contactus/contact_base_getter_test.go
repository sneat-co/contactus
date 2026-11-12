// Copyright 2026 Sneat.app
package dbo4contactus

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestContactDboGetContactBase(t *testing.T) {
	var absent *ContactDbo
	require.Nil(t, absent.GetContactBase())
	contact := new(ContactDbo)
	require.Same(t, &contact.ContactBase, contact.GetContactBase())
	contact.GetContactBase().UserID = "native-system"
	require.Equal(t, "native-system", contact.UserID)
}
