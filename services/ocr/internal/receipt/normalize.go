package receipt

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	ignoreRe        = regexp.MustCompile(`(?i)^\s*(summe|total|gesamt|zwischensumme|subtotal|zu zahlen|betrag|bar|gegeben|rückgeld|rueckgeld|wechselgeld|change|ec[- ]?karte|girocard|kartenzahlung|visa|mastercard|mwst|ust|netto|brutto|steuer|vat|tax)\b`)
	discountRe      = regexp.MustCompile(`(?i)(rabatt|preisvorteil|aktion|nachlass|ermäßigung|ermaessigung|discount|sofortrabatt|treuerabatt|lidl plus|payback.*rabatt)`)
	couponRe        = regexp.MustCompile(`(?i)(coupon|gutschein|voucher|bonus|warenkorbrabatt|einkaufsrabatt)`)
	depositReturnRe = regexp.MustCompile(`(?i)(leergut|pfandrückgabe|pfandrueckgabe|pfandbon|bottle return|deposit return)`)
	depositRe       = regexp.MustCompile(`(?i)(pfand|einweg|mehrweg|deposit)`)
)

// classify combines the model's kind with keyword rules (keywords win for
// totals and deposits, which models sometimes mislabel).
func classify(l RawLine, gross int64) string {
	text := strings.TrimSpace(l.Text)
	switch {
	case ignoreRe.MatchString(text):
		return KindIgnore
	case depositReturnRe.MatchString(text):
		return KindDepositReturn
	case depositRe.MatchString(text):
		if gross < 0 {
			return KindDepositReturn
		}
		return KindDeposit
	}
	switch k := strings.ToLower(strings.TrimSpace(l.Kind)); k {
	case KindDiscount, KindCoupon, KindIgnore, KindDeposit, KindDepositReturn:
		return k
	}
	if couponRe.MatchString(text) && gross <= 0 {
		return KindCoupon
	}
	if discountRe.MatchString(text) && gross <= 0 {
		return KindDiscount
	}
	return KindItem
}

func cleanName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for utf8.RuneCountInString(s) > 300 {
		r := []rune(s)
		s = string(r[:300])
	}
	return s
}

// Normalize converts a raw extraction into minor units and reconciles it.
// defaultConfidence applies to lines without a model confidence.
func Normalize(raw RawReceipt, defaultConfidence float64) ExtractedReceipt {
	out := ExtractedReceipt{
		MerchantName: cleanName(raw.MerchantName),
		CurrencyCode: NormalizeCurrency(raw.Currency),
		Items:        []ExtractedItem{},
	}
	if raw.TransactionDate != "" {
		if d, ok := ParseDate(raw.TransactionDate); ok {
			out.TransactionDate = d
		} else {
			out.Warnings = append(out.Warnings, fmt.Sprintf("could not read the date %q", raw.TransactionDate))
		}
	}
	exp := MinorExponent(out.CurrencyCode)
	for i, l := range raw.Lines {
		// Detail rows ("2 x 1,19") set the quantity of the product above.
		probe := l.Row
		if probe == "" {
			probe = l.Text
		}
		if strings.EqualFold(strings.TrimSpace(l.Kind), KindDetail) || detailRe.MatchString(probe) {
			if q, ok := DetailQuantity(probe); ok && len(out.Items) > 0 {
				out.Items[len(out.Items)-1].Quantity = q
			}
			continue
		}
		if row := strings.TrimSpace(l.Row); row != "" {
			name, amt, ok := SplitRow(row)
			if !ok {
				continue // header / footer text without an amount
			}
			l.Text, l.Amount = name, Flex(amt)
		}
		name := cleanName(l.Text)
		amount, err := ParseAmount(string(l.Amount), exp)
		if err != nil {
			if name != "" && !ignoreRe.MatchString(name) {
				out.Warnings = append(out.Warnings, fmt.Sprintf("line %d (%q): unreadable amount %q", i+1, name, string(l.Amount)))
			}
			continue
		}
		conf := defaultConfidence
		if l.Confidence != nil && *l.Confidence >= 0 && *l.Confidence <= 1 {
			conf = *l.Confidence
		}
		switch classify(l, amount) {
		case KindIgnore:
			continue
		case KindDiscount:
			d := abs(amount)
			if n := len(out.Items); n > 0 {
				prev := &out.Items[n-1]
				if prev.GrossAmountMinor > 0 && prev.DiscountMinor+d <= prev.GrossAmountMinor {
					prev.DiscountMinor += d
					continue
				}
			}
			out.BillDiscountMinor += d
			out.Warnings = append(out.Warnings, fmt.Sprintf("line %d (%q): discount could not be matched to an item; applied to the whole bill", i+1, name))
		case KindCoupon:
			out.BillDiscountMinor += abs(amount)
		case KindDepositReturn:
			out.Items = append(out.Items, ExtractedItem{RawName: name, Quantity: ParseQuantity(string(l.Quantity)),
				GrossAmountMinor: -abs(amount), SuggestedCategory: strings.TrimSpace(l.SuggestedCategory), Confidence: conf, Page: l.Page})
		default: // item, deposit
			if name == "" {
				name = "Item"
			}
			out.Items = append(out.Items, ExtractedItem{RawName: name, Quantity: ParseQuantity(string(l.Quantity)),
				GrossAmountMinor: amount, SuggestedCategory: strings.TrimSpace(l.SuggestedCategory), Confidence: conf, Page: l.Page})
		}
	}
	if string(raw.Total) != "" {
		if t, err := ParseAmount(string(raw.Total), exp); err == nil {
			out.RawTotalMinor = t
			if computed := Computed(out); computed != t {
				out.Warnings = append(out.Warnings, fmt.Sprintf("printed total %s does not match the sum of the lines %s; check for missing or duplicated lines",
					format(t, exp), format(computed, exp)))
			}
		}
	}
	if len(out.Items) == 0 {
		out.Warnings = append(out.Warnings, "no line items were recognized")
	}
	return out
}

// Computed is Σ gross − Σ item discounts − bill discount.
func Computed(r ExtractedReceipt) int64 {
	var sum int64
	for _, it := range r.Items {
		sum += it.GrossAmountMinor - it.DiscountMinor
	}
	return sum - r.BillDiscountMinor
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func format(v int64, exp int) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	if exp == 0 {
		return fmt.Sprintf("%s%d", sign, v)
	}
	p := int64(1)
	for i := 0; i < exp; i++ {
		p *= 10
	}
	return fmt.Sprintf("%s%d,%0*d", sign, v/p, exp, v%p)
}
