package export

import (
	"strings"
	"testing"
	"time"

	"earshot/internal/session"
)

func sample() *session.Session {
	return &session.Session{
		Title:    "Design review",
		Started:  time.Date(2026, 11, 27, 14, 2, 0, 0, time.Local),
		Duration: 47*time.Minute + 12*time.Second,
		Speakers: []session.Speaker{{ID: "a", Name: "Ada", Color: 0}, {ID: "you", Name: "You", Color: 4}},
		Segments: []session.Segment{
			{Start: 12 * time.Second, End: 21 * time.Second, Speaker: "a", Text: "Let's start with the capture layer."},
			{Start: 41 * time.Second, End: 52 * time.Second, Speaker: "you", Text: "I can add a watcher."},
		},
	}
}

func TestMarkdown(t *testing.T) {
	out := string(Render(sample(), Markdown))
	for _, want := range []string{"# Design review", "2 speakers", "**00:12 · Ada**", "**00:41 · You**"} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown missing %q:\n%s", want, out)
		}
	}
}

func TestSubtitles(t *testing.T) {
	srt := string(Render(sample(), SRT))
	if !strings.Contains(srt, "1\n00:12.000 --> 00:21.000\nAda: Let's start") {
		t.Errorf("bad SRT:\n%s", srt)
	}
	vtt := string(Render(sample(), VTT))
	if !strings.HasPrefix(vtt, "WEBVTT") || !strings.Contains(vtt, "<v You>I can add") {
		t.Errorf("bad VTT:\n%s", vtt)
	}
}

func TestTextAndJSON(t *testing.T) {
	txt := string(Render(sample(), Text))
	if !strings.Contains(txt, "[00:12] Ada: Let's start") {
		t.Errorf("bad text:\n%s", txt)
	}
	js := string(Render(sample(), JSON))
	if !strings.Contains(js, `"title": "Design review"`) {
		t.Errorf("bad JSON:\n%s", js)
	}
}
