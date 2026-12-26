package actions4contactus

// Deterministic interpretation rules for the mock LLM
// (sneat-go-core/convo/convollm/llmmock), migrated from that package's
// package-private grammar so Contactus is the only place that knows its own
// conversational vocabulary. Attached to the catalog via Catalog().MustWithRules.

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sneat-co/sneat-go-core/convospec"
)

var (
	reAddContact1 = regexp.MustCompile(`^add (?:contact|new contact) (.+)$`)
	reAddContact2 = regexp.MustCompile(`^add (.+?) to (?:my )?contacts$`)
	reDelContact  = regexp.MustCompile(`^(?:delete|remove) contact (.+)$`)
	reListContact = regexp.MustCompile(`^(?:list|show|what are) (?:my )?contacts\??$`)
	rePhone       = regexp.MustCompile(`\+?\d[\d\s-]{5,}\d`)
	reEmail       = regexp.MustCompile(`[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}`)
)

// Rules are the declarative rules for this catalog: single-pattern, single
// capture matches with no conditional target, so a plain Rule expresses them
// exactly (and gets validated against createDef/listDef/deleteDef's ArgDefs).
// Order does not matter between them (their patterns are prefix-disjoint:
// "add"/"delete"/"remove" vs "list"/"show"/"what are"), so both keep the
// default Priority.
var Rules = []convospec.Rule{
	{Pattern: reDelContact, ActionID: "contacts.delete", Args: map[string]any{"name": "$1"}},
	{Pattern: reListContact, ActionID: "contacts.list", Args: map[string]any{}},
}

// RuleFuncs holds ruleCreateContact: it needs a RuleFunc because it extracts
// an optional phone AND an optional email out of the same free-text tail
// (two independent sub-matches feeding one call, not one pattern's capture
// groups), title-cases the resulting name, and falls back to a "clarify"
// call (a different ActionID) when nothing is left to use as a name — none
// of which a declarative Rule (one pattern, one target action, $n
// substitution only) can express.
var RuleFuncs = []convospec.RuleFunc{ruleCreateContact}

func ruleCreateContact(text string, _ time.Time) ([]convospec.ActionCall, bool) {
	var rest string
	if m := reAddContact1.FindStringSubmatch(text); m != nil {
		rest = m[1]
	} else if m := reAddContact2.FindStringSubmatch(text); m != nil {
		rest = m[1]
	} else {
		return nil, false
	}
	args := map[string]any{}
	if phone := rePhone.FindString(rest); phone != "" {
		args["phone"] = strings.TrimSpace(phone)
		rest = strings.Replace(rest, phone, "", 1)
	}
	if email := reEmail.FindString(rest); email != "" {
		args["email"] = email
		rest = strings.Replace(rest, email, "", 1)
	}
	name := strings.Trim(strings.Join(strings.Fields(rest), " "), " ,")
	if name == "" {
		return []convospec.ActionCall{{
			ActionID: "clarify",
			Args:     map[string]any{"question": "What is the contact's name?"},
		}}, true
	}
	args["name"] = title(name)
	return []convospec.ActionCall{{ActionID: "contacts.create", Args: args}}, true
}

// title capitalises the first letter of each word (input is already
// lower-cased by the mock's normalization before rules run).
func title(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		first, size := utf8.DecodeRuneInString(w)
		words[i] = string(unicode.ToUpper(first)) + w[size:]
	}
	return strings.Join(words, " ")
}
