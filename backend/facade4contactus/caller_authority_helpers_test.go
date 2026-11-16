package facade4contactus

import "github.com/sneat-co/contactus/backend/dal4contactus"

// callerWithRoles is the authority of a caller whose one brief holds roles
// (authority4contactus.ResolveCaller): the only way a test, like a gate,
// obtains a callerAuthority.
func callerWithRoles(roles ...string) callerAuthority {
	module := dal4contactus.NewContactusSpaceEntry(testSpaceID).Data
	brief := validMembershipBrief("callerc")
	brief.UserID, brief.Roles = "caller", roles
	module.AddContact("callerc", brief)
	return callerContact(module, "caller")
}
