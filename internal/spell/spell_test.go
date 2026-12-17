package spell

import "testing"

func TestFixItalianWord(t *testing.T) {
	in := "C'è il capoteno che vorrebbe..."
	got, n := Fix(in, "it")
	want := "C'è il capotreno che vorrebbe..."
	if got != want || n != 1 {
		t.Fatalf("Fix = %q (%d), want %q (1)", got, n, want)
	}
}

func TestFixKeepsPunctuation(t *testing.T) {
	got, _ := Fix("il capoteno, poi", "it")
	if got != "il capotreno, poi" {
		t.Fatalf("got %q", got)
	}
}

func TestFixSkipsNamesAndKnownWords(t *testing.T) {
	for _, in := range []string{"Erico Papi", "il treno arriva", "Paolo Cannone"} {
		if got, n := Fix(in, "it"); got != in || n != 0 {
			t.Errorf("Fix(%q) = %q (%d)", in, got, n)
		}
	}
}

func TestFixEnglishWord(t *testing.T) {
	got, n := Fix("a short transcipt", "en")
	if got != "a short transcript" || n != 1 {
		t.Fatalf("Fix = %q (%d)", got, n)
	}
}

func TestFixSkipsCapitalizedAndDigits(t *testing.T) {
	for _, in := range []string{"Capoteno", "capoteno2", "1234"} {
		if got, n := Fix(in, "it"); got != in || n != 0 {
			t.Errorf("Fix(%q) = %q (%d)", in, got, n)
		}
	}
}
