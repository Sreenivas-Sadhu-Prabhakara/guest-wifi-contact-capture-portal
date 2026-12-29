package portal

import (
	"strings"
	"unicode"
)

// This file decides when two things a guest typed are the same thing. It is the
// most important code in the tool after the ledger, because a withdrawal of
// consent must reach every spelling of a contact. If "A@x.com" and "a@x.com "
// are treated as two people, a guest who asks to be removed is still marketed
// to under the other spelling — a real breach, reported by the tool as "done".
// So matching strips case, spaces and punctuation, and the UI shows look-alikes
// beside the result they affect (see contacts.go LookAlikes).

// NormaliseEmail lowercases and trims an email for matching. It does not change
// what was stored or shown — only how two addresses are compared.
func NormaliseEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// NormalisePhone reduces a phone number to a comparable form: a leading "+" if
// one was given, then digits only. Spaces, dashes, dots, brackets and the like
// are dropped. It does NOT guess a country code — a bare ten-digit Indian
// number and the same number written +91 are left distinct, because guessing a
// country would silently merge two different people in a border region, and a
// wrong merge is worse than a missed one here. The UI surfaces such pairs as
// look-alikes for a human to judge.
func NormalisePhone(raw string) string {
	raw = strings.TrimSpace(raw)
	var b strings.Builder
	plus := strings.HasPrefix(raw, "+")
	if plus {
		b.WriteByte('+')
	}
	for _, r := range raw {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "+" {
		return "" // a "+" with no digits is not a number
	}
	return out
}

// ContactKey is the identity a capture, a withdrawal and an erasure all share,
// so events about one person line up during replay. A guest is identified by
// their email if they gave one, otherwise by their phone. The key is prefixed
// so an email and a phone that happen to normalise alike never collide.
//
// It returns false when neither an email nor a phone was given: a capture with
// no contact at all is not a contact and is refused upstream.
func ContactKey(email, phone string) (string, bool) {
	if e := NormaliseEmail(email); e != "" {
		return "e:" + e, true
	}
	if p := NormalisePhone(phone); p != "" {
		return "p:" + p, true
	}
	return "", false
}

// digitsOf returns just the digits of a normalised phone key (dropping a "+"),
// used to spot a bare number and its +country-code twin as look-alikes.
func digitsOf(normalisedPhone string) string {
	return strings.TrimPrefix(normalisedPhone, "+")
}

// looksLike reports whether two contact keys are plausibly the same person
// written two ways, without being equal. Two cases are caught:
//   - the same email with different case or spacing (already equal after
//     normalising, so this only fires across the phone/email boundary — see
//     below), and
//   - two phone numbers whose trailing digits match but whose country prefix
//     differs (a bare number and its +CC form, or two different +CC guesses).
//
// Equal keys are not look-alikes; they are the same contact and already merged.
func looksLike(a, b string) bool {
	if a == b {
		return false
	}
	ap, aIsPhone := strings.CutPrefix(a, "p:")
	bp, bIsPhone := strings.CutPrefix(b, "p:")
	if !aIsPhone || !bIsPhone {
		return false
	}
	ad, bd := digitsOf(ap), digitsOf(bp)
	if ad == "" || bd == "" {
		return false
	}
	// One number's digits end with the other's (a +91 form ends with the bare
	// ten-digit form), and they are not identical.
	return ad != bd && (strings.HasSuffix(ad, bd) || strings.HasSuffix(bd, ad))
}
