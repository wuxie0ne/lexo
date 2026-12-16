package instance

import "testing"

func TestLegacyDetection(t *testing.T) {
	const class = "WailsWebviewWindow"
	for _, popup := range []string{"Lexo · input", "Lexo · insight"} {
		seen := make(windowsByPID)
		if seen.match(0, class, popup) || seen.match(1, class, "Lexo") || seen.match(2, class, popup) || seen.match(1, "Other", popup) || seen.match(1, class, "Lexo · other") {
			t.Fatal("matched unrelated windows")
		}
		if !seen.match(1, class, popup) || !seen.match(2, class, "Lexo") {
			t.Fatal("missed a legacy copy")
		}
	}
}
