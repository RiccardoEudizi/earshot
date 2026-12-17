package pipeline

import (
	"testing"
	"time"

	"earshot/internal/session"
	"earshot/internal/speech"
)

func TestWordsFromResult(t *testing.T) {
	res := speech.Transcript{
		Text: "Well, I don't know.",
		Words: []speech.Word{
			{Text: "Well,", Start: 0.2, End: 0.4},
			{Text: "I", Start: 0.5, End: 0.6},
			{Text: "don't", Start: 0.7, End: 0.85},
			{Text: "know.", Start: 0.9, End: 1.1},
		},
	}
	words := wordsFromResult(res, 2*time.Second)
	if len(words) != 4 {
		t.Fatalf("got %d words: %+v", len(words), words)
	}
	want := []string{"Well,", "I", "don't", "know."}
	for i, w := range words {
		if w.Text != want[i] {
			t.Errorf("word %d is %q, want %q", i, w.Text, want[i])
		}
		if w.Start < 2*time.Second {
			t.Errorf("word %d lost the offset: %v", i, w.Start)
		}
	}
	if d := words[0].End - 2400*time.Millisecond; d < -2*time.Millisecond || d > 2*time.Millisecond {
		t.Errorf("word end = %v, want 2.4s", words[0].End)
	}
}

func TestSplitWordsAtTurns(t *testing.T) {
	names := map[int]session.Speaker{
		0: {ID: "d1", Name: "Speaker 1"},
		1: {ID: "d2", Name: "Speaker 2"},
	}
	seg := session.Segment{
		Start:   0,
		End:     3 * time.Second,
		Speaker: "d1",
		Source:  "system",
		Words: []session.Word{
			{Text: "Yes", Start: 100 * time.Millisecond, End: 400 * time.Millisecond},
			{Text: "I", Start: 500 * time.Millisecond, End: 600 * time.Millisecond},
			{Text: "agree.", Start: 700 * time.Millisecond, End: 1100 * time.Millisecond},
			{Text: "Then", Start: 1500 * time.Millisecond, End: 1800 * time.Millisecond},
			{Text: "let's", Start: 1900 * time.Millisecond, End: 2200 * time.Millisecond},
			{Text: "ship", Start: 2300 * time.Millisecond, End: 2500 * time.Millisecond},
			{Text: "it.", Start: 2600 * time.Millisecond, End: 2800 * time.Millisecond},
		},
	}
	turns := []speech.Turn{
		{Start: 0, End: 1.2, Speaker: 0},
		{Start: 1.4, End: 3.0, Speaker: 1},
	}
	parts := splitWords(seg, turns, names)
	if len(parts) != 2 {
		t.Fatalf("got %d parts: %+v", len(parts), parts)
	}
	if parts[0].Speaker != "d1" || parts[0].Text != "Yes I agree." {
		t.Errorf("first part %+v", parts[0])
	}
	if parts[1].Speaker != "d2" || parts[1].Text != "Then let's ship it." {
		t.Errorf("second part %+v", parts[1])
	}
	if parts[0].End > parts[1].Start {
		t.Error("parts overlap")
	}
}

func TestMergeAdjacent(t *testing.T) {
	in := []session.Segment{
		{Start: 0, End: time.Second, Speaker: "d1", Text: "Hello", Source: "system"},
		{Start: 1200 * time.Millisecond, End: 2 * time.Second, Speaker: "d1", Text: "again", Source: "system"},
		{Start: 3 * time.Second, End: 4 * time.Second, Speaker: "d2", Text: "Hi", Source: "system"},
	}
	out := mergeAdjacent(in)
	if len(out) != 2 {
		t.Fatalf("got %d rows, want 2", len(out))
	}
	if out[0].Text != "Hello again" || out[0].End != 2*time.Second {
		t.Errorf("merge made %+v", out[0])
	}
}

func TestSmoothSpeakerRuns(t *testing.T) {
	short := []string{"d1", "d1", "d2", "d1", "d1", "d1"}
	smoothSpeakerRuns(short, 3)
	for i, id := range short {
		if id != "d1" {
			t.Fatalf("word %d still %s: %v", i, id, short)
		}
	}
	long := []string{"d1", "d1", "d2", "d2", "d2", "d1"}
	smoothSpeakerRuns(long, 3)
	if long[2] != "d2" || long[3] != "d2" || long[4] != "d2" {
		t.Fatalf("real turn was smoothed: %v", long)
	}
}

func TestMergeShortTails(t *testing.T) {
	in := []session.Segment{
		{Start: 0, End: 400 * time.Millisecond, Speaker: "d1", Text: "Tu sei", Source: "system"},
		{Start: 400 * time.Millisecond, End: 2 * time.Second, Speaker: "d2", Text: "venuto perché", Source: "system"},
		{Start: 2 * time.Second, End: 2400 * time.Millisecond, Speaker: "d1", Text: "No,", Source: "system"},
		{Start: 2400 * time.Millisecond, End: 3 * time.Second, Speaker: "d2", Text: "questo topic", Source: "system"},
		{Start: 3 * time.Second, End: 3400 * time.Millisecond, Speaker: "d1", Text: "Dai!", Source: "system"},
		{Start: 3500 * time.Millisecond, End: 4 * time.Second, Speaker: "d2", Text: "va bene", Source: "system"},
	}
	out := mergeShortTails(in)
	if len(out) != 4 {
		t.Fatalf("got %d rows: %+v", len(out), out)
	}
	if out[0].Speaker != "d2" || out[0].Text != "Tu sei venuto perché" || out[0].Start != 0 {
		t.Errorf("first row %+v", out[0])
	}
	if out[1].Speaker != "d2" || out[1].Text != "No, questo topic" {
		t.Errorf("second row %+v", out[1])
	}
	if out[2].Text != "Dai!" {
		t.Errorf("terminal punctuation row was merged: %+v", out[2])
	}
}

func TestMergeShortTailIntoSameSpeakerCorrection(t *testing.T) {
	in := []session.Segment{
		{Start: 0, End: 500 * time.Millisecond, Speaker: "d1", Text: "sempre da", Source: "system"},
		{Start: 500 * time.Millisecond, End: 3 * time.Second, Speaker: "d1", Text: "Chi ti circondi", Original: "chi ti circondi", Corrected: true, Source: "system"},
	}
	out := mergeShortTails(in)
	if len(out) != 1 {
		t.Fatalf("got %d rows: %+v", len(out), out)
	}
	if out[0].Text != "sempre da Chi ti circondi" || out[0].Original != "sempre da chi ti circondi" {
		t.Errorf("row %+v", out[0])
	}
}
