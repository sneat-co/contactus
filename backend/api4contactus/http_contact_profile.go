package api4contactus

import (
	"net/http"

	"github.com/sneat-co/contactus/backend/dto4contactus"
	"github.com/sneat-co/contactus/backend/facade4contactus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/sneat-go-core/facade"
)

type webContactProfile struct {
	dto4contactus.ContactProfile
	// Shadow the chat summary's role flag so the web editor does not receive it.
	IsChild *bool `json:"isChild,omitempty"`
}

func httpGetContactProfile(w http.ResponseWriter, r *http.Request) {
	var request dto4contactus.ContactProfileRequest
	apicore.HandleAuthenticatedRequestWithBody(w, r, &request, verify.DefaultJsonWithAuthRequired, http.StatusOK,
		func(ctx facade.ContextWithUser) (any, error) {
			profile, err := facade4contactus.GetContactProfile(ctx, request)
			return webContactProfile{ContactProfile: profile}, err
		})
}

func httpSaveContactProfile(w http.ResponseWriter, r *http.Request) {
	var request dto4contactus.ContactProfileEdit
	apicore.HandleAuthenticatedRequestWithBody(w, r, &request, verify.DefaultJsonWithAuthRequired, http.StatusOK,
		func(ctx facade.ContextWithUser) (any, error) {
			profile, err := facade4contactus.SaveContactProfile(ctx, request)
			return webContactProfile{ContactProfile: profile}, err
		})
}
