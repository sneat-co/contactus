package dto4contactus

// ActiveSpaceMemberContact is the ID and display label of a Space member
// suggestion. Validate the selected ID before using it as a participant.
type ActiveSpaceMemberContact struct {
	ContactID   string `json:"contactID"`
	DisplayName string `json:"displayName"`
}
