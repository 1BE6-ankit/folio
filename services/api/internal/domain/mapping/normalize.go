// Package mapping implements Folio's auto-learning item mappings: the
// normalization that keys them and the top-5 ranking that turns history into a
// default mapping plus up to four one-tap alternatives.
package mapping

import (
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// foldDiacritics maps "Müller" -> "Muller" so OCR output that drops umlauts
// matches what the user typed.
var foldDiacritics = transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// legalSuffixes are company-form tokens stripped from merchant names so
// "PENNY Markt GmbH" and "Penny Markt" share one key.
var legalSuffixes = map[string]bool{
	"gmbh": true, "mbh": true, "ag": true, "kg": true, "kgaa": true, "ohg": true, "gbr": true,
	"ug": true, "se": true, "ek": true, "e.k": true, "co": true, "ltd": true, "inc": true,
	"llc": true, "plc": true, "sarl": true, "sas": true, "bv": true, "nv": true, "srl": true,
}

// NormalizeName normalizes a raw receipt item name or display label: Unicode
// compatibility folding, diacritics removal, ß -> ss, lower case, every run of
// non-alphanumeric characters (except '%') collapsed to one space.
//
//	"BIO  Blattspinat*450g" -> "bio blattspinat 450g"
//	"Müller Milch 1,5%"     -> "muller milch 1 5%"
func NormalizeName(s string) string {
	folded, _, err := transform.String(foldDiacritics, s)
	if err != nil {
		folded = s
	}
	folded = strings.ReplaceAll(folded, "ß", "ss")
	folded = strings.ReplaceAll(folded, "ẞ", "ss")
	folded = strings.ToLower(folded)
	var b strings.Builder
	b.Grow(len(folded))
	space := false
	for _, r := range folded {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '%' {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
			continue
		}
		space = true
	}
	return b.String()
}

// NormalizeMerchant normalizes a merchant name like NormalizeName and drops
// trailing legal-form tokens ("GmbH & Co. KG").
func NormalizeMerchant(s string) string {
	tokens := strings.Fields(NormalizeName(s))
	for len(tokens) > 1 && legalSuffixes[tokens[len(tokens)-1]] {
		tokens = tokens[:len(tokens)-1]
	}
	return strings.Join(tokens, " ")
}
