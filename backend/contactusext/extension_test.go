package contactusext

import (
	"sync"
	"testing"

	"github.com/sneat-co/sneat-ext-contracts/contactus/contactusmodels/const4contactus"
	"github.com/sneat-co/sneat-go-core/extension"
)

var contactusTestExtensionOnce sync.Once
var contactusTestExtension extension.Config

func registeredContactusTestExtension() extension.Config {
	contactusTestExtensionOnce.Do(func() { contactusTestExtension = Extension() })
	return contactusTestExtension
}
func TestModule(t *testing.T) {
	m := registeredContactusTestExtension()
	extension.AssertExtension(t, m, extension.Expected{
		ExtID:         const4contactus.ExtensionID,
		HandlersCount: 10,
		DelayersCount: 1,
	})

	if item := contactDboFactory.NewItemDbo(); item == nil {
		t.Fatal("expected non-nil item dbo")
	}
	if mod := contactDboFactory.NewSpaceModuleDbo(); mod == nil {
		t.Fatal("expected non-nil space module dbo")
	}
}
