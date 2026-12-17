package proofread

import (
	"strings"
	"testing"

	"earshot/internal/session"
)

func TestCleanOutput(t *testing.T) {
	cases := map[string]string{
		"`I went home.`":                              "I went home.",
		"Corrected: I went home.":                     "I went home.",
		"**I went home.**":                            "I went home.",
		"Here is the corrected line:\nI went home.\n": "I went home.",
	}
	for in, want := range cases {
		if got := cleanOutput(in); got != want {
			t.Errorf("clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReviewAcceptsInPlaceFixes(t *testing.T) {
	cases := [][2]string{
		{"I has went to the store.", "I have went to the store."},
		{"She dont like when people interrupts her.", "She doesn't like when people interrupt her."},
		{"We was discussing the audio pipeline and it dont work well.", "We were discussing the audio pipeline and it doesn't work well."},
		{"The meeting is at too oclock.", "The meeting is at two o'clock."},
		{"balk podcast", "Balk podcast."},
		{"Su Nintendo Switch 2, il grande calcio, è sempre con te.", "Su Nintendo Switch 2, il grande calcio è sempre con te."},
	}
	for _, c := range cases {
		r := Review(c[0], c[1])
		if r.Verdict != Accepted || !r.Changed() {
			t.Errorf("rejected %q -> %q: %+v", c[0], c[1], r)
		}
	}
}

func TestReviewRejectsWordSwapsAndParaphrase(t *testing.T) {
	cases := [][2]string{
		{"Ma dai, ma non è vero, ieri ne avevo trenta, scusa.", "Ma dai, non è vero, qui avevo trenta."},
		{"Che è una merda.", "La cosa è merda."},
		{"No! Senta signore!", "Signore!"},
		{"Scantinati, capito, dove si fanno cose che non si devono.", "Scantinati, capito, si fanno cose che non si devono."},
		{"Torna il villaggio di Natale di Atreiu, dal 4 al 13 dicembre, a Circo Massimo.", "Il villaggio di Natale di Atreiu, dal 4 al 13 dicembre, è a Circo Massimo."},
		{"I has went to the store yesterday and buyed two apple.", "You went to the store yesterday and bought two apples."},
		{"Balk podcast.", "Balk podcast"},
		{"Che è una merda.", "Che è una merda"},
		{"perché lo fai ancora?", "Perché lo fai ancora."},
		{"ma come stavo sul cazzo la madre di fare? Io non lo so per sé.", "ma come stavo sul cazzo la madre di fare? io non lo so per sé."},
		{"Italia uno! Ancora!", "Italia uno! Ancora"},
	}
	for _, c := range cases {
		r := Review(c[0], c[1])
		if r.Verdict != Rejected {
			t.Errorf("accepted %q -> %q: %+v", c[0], c[1], r)
		}
	}
}

func TestReviewRejectsLargeRewrite(t *testing.T) {
	r := Review("We discussed the audio pipeline and the new speaker model.",
		"Today we covered a completely different topic about video processing.")
	if r.Verdict != Rejected {
		t.Fatalf("accepted a rewrite: %+v", r)
	}
}

func TestReviewRejectsChangedNumbers(t *testing.T) {
	r := Review("The meeting is at 10:30 in room 4.", "The meeting is at 11:30 in room 4.")
	if r.Verdict != Rejected {
		t.Fatalf("accepted changed numbers: %+v", r)
	}
}

func TestDiff(t *testing.T) {
	d := ComputeDiff("We was late for the two o'clock meeting.", "We were late for the two o'clock meeting.")
	if d.Edits == 0 || len(d.Ops) == 0 {
		t.Fatalf("diff %+v", d)
	}
	if d.Rate <= 0 || d.Rate > 1 {
		t.Fatalf("rate %v", d.Rate)
	}
}

func TestSystemPromptLanguage(t *testing.T) {
	if !strings.Contains(systemPrompt("it"), "Italian") {
		t.Fatal("language missing")
	}
	if strings.Contains(systemPrompt("auto"), "Italian") {
		t.Fatal("auto should not name a language")
	}
}

func TestSanitizeRevertsOldCorrections(t *testing.T) {
	s := &session.Session{Segments: []session.Segment{
		{Text: "Ma dai, non è vero, qui avevo trenta.", Original: "Ma dai, ma non è vero, ieri ne avevo trenta, scusa.", Corrected: true},
		{Text: "She doesn't like it.", Original: "She dont like it.", Corrected: true},
		{Text: "Balk podcast", Original: "Balk podcast.", Corrected: true},
		{Text: "untouched"},
	}}
	if n := Sanitize(s); n != 2 {
		t.Fatalf("reverted %d, want 2", n)
	}
	if s.Segments[0].Corrected || s.Segments[0].Text != s.Segments[0].Original {
		t.Errorf("paraphrase stayed: %+v", s.Segments[0])
	}
	if !s.Segments[1].Corrected || s.Segments[1].Text != "She doesn't like it." {
		t.Errorf("in-place fix was lost: %+v", s.Segments[1])
	}
	if s.Segments[2].Corrected {
		t.Errorf("punctuation removal stayed: %+v", s.Segments[2])
	}
}
