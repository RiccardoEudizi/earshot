// Package session holds the recordings and their transcripts.
package session

import (
	"fmt"
	"time"
)

// Speaker is one voice in a session. Color indexes the speaker palette.
type Speaker struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color int    `json:"color"`
}

// Word is one word and when it was said. The timestamps let a segment
// that spans two speakers be split at the boundary.
type Word struct {
	Text  string        `json:"text"`
	Start time.Duration `json:"start"`
	End   time.Duration `json:"end"`
}

// Segment is one utterance, from Start to End in the recording.
type Segment struct {
	Start     time.Duration `json:"start"`
	End       time.Duration `json:"end"`
	Speaker   string        `json:"speaker"`
	Text      string        `json:"text"`
	Source    string        `json:"source,omitempty"` // "system" or "mic"
	Words     []Word        `json:"words,omitempty"`
	Original  string        `json:"original,omitempty"`  // text before proofreading
	Corrected bool          `json:"corrected,omitempty"` // proofreading changed this row
}

// Session is a recording and its transcript.
type Session struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Started  time.Time     `json:"started"`
	Duration time.Duration `json:"duration"`
	Language string        `json:"language"`
	Audio    string        `json:"audio,omitempty"`
	Speakers []Speaker     `json:"speakers"`
	Segments []Segment     `json:"segments"`
}

// Speaker returns the speaker with the given ID, or a fallback.
func (s *Session) Speaker(id string) Speaker {
	for _, sp := range s.Speakers {
		if sp.ID == id {
			return sp
		}
	}
	return Speaker{ID: id, Name: id, Color: 0}
}

// SpeakerCount counts the speakers who have said something.
func (s *Session) SpeakerCount() int {
	seen := make(map[string]bool, len(s.Speakers))
	for _, seg := range s.Segments {
		seen[seg.Speaker] = true
	}
	return len(seen)
}

// SpeakerSummary describes how many speakers said something.
func (s *Session) SpeakerSummary() string {
	switch n := s.SpeakerCount(); n {
	case 0:
		return "no speech"
	case 1:
		return "1 speaker"
	default:
		return fmt.Sprintf("%d speakers", n)
	}
}

// Clock renders a duration as h:mm:ss, or m:ss under an hour.
func Clock(d time.Duration) string {
	return formatDuration(d, true)
}

// Stamp renders a position as m:ss without zero padding the minutes.
func Stamp(d time.Duration) string {
	return formatDuration(d, false)
}

func formatDuration(d time.Duration, padMinutes bool) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	h := int(d / time.Hour)
	m := int(d/time.Minute) % 60
	sec := int(d/time.Second) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	if padMinutes {
		return fmt.Sprintf("%02d:%02d", m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// Ago is a short relative day label, as a session list shows it.
func Ago(t time.Time) string {
	now := time.Now()
	y, m, d := now.Date()
	ty, tm, td := t.Local().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	that := time.Date(ty, tm, td, 0, 0, 0, 0, now.Location())
	switch days := int(today.Sub(that).Hours() / 24); {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return t.Format("Monday")
	default:
		return t.Format("Jan 2")
	}
}
