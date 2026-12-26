package ai

import "testing"

func TestStripPriceConversionAndCurrencyNames(t *testing.T) {
	got := stripPriceConversion("1 神聖石（約 320 崇高石）")
	if got != "1 神聖石" {
		t.Fatalf("conversion note kept: %q", got)
	}
	kept := stripPriceConversion("1 崇高石（清倉）")
	if kept != "1 崇高石（清倉）" {
		t.Fatalf("clearance note should stay for UI sub-line: %q", kept)
	}
	if traditionalizeCurrencyNames("99 waystone 與 divine") != "99 換界石 與 神聖石" {
		t.Fatalf("currency names: %q", traditionalizeCurrencyNames("99 waystone 與 divine"))
	}
}
