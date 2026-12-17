// Package export writes a session as text, Markdown, SRT, VTT or JSON.
package export

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"earshot/internal/session"
)

// Format is an export file type.
type Format int

const (
	Markdown Format = iota
	SRT
	VTT
	Text
	JSON
)

// Formats lists them in the order the sheet shows them.
var Formats = []Format{Markdown, SRT, VTT, Text, JSON}

// Name is what the format is called.
func (f Format) Name() string {
	switch f {
	case SRT:
		return "SubRip (.srt)"
	case VTT:
		return "WebVTT (.vtt)"
	case Text:
		return "Plain text (.txt)"
	case JSON:
		return "JSON (.json)"
	default:
		return "Markdown (.md)"
	}
}

// Ext is the file extension without the dot.
func (f Format) Ext() string {
	switch f {
	case SRT:
		return "srt"
	case VTT:
		return "vtt"
	case Text:
		return "txt"
	case JSON:
		return "json"
	default:
		return "md"
	}
}

// Render returns the session in the format.
func Render(s *session.Session, f Format) []byte {
	switch f {
	case SRT:
		return []byte(renderSRT(s))
	case VTT:
		return []byte(renderVTT(s))
	case Text:
		return []byte(renderText(s))
	case JSON:
		data, _ := json.MarshalIndent(s, "", "  ")
		return append(data, '\n')
	default:
		return []byte(renderMarkdown(s))
	}
}

func stamp(d time.Duration) string {
	ms := d.Milliseconds()
	h := ms / 3600000
	m := (ms / 60000) % 60
	sec := (ms / 1000) % 60
	milli := ms % 1000
	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, sec, milli)
	}
	return fmt.Sprintf("%02d:%02d.%03d", m, sec, milli)
}

func short(d time.Duration) string {
	ms := d.Milliseconds()
	h := ms / 3600000
	m := (ms / 60000) % 60
	sec := (ms / 1000) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

func renderText(s *session.Session) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n%s\n\n", s.Title, s.Started.Format("January 2, 2006 · 15:04"))
	for _, seg := range s.Segments {
		fmt.Fprintf(&b, "[%s] %s: %s\n", short(seg.Start), s.Speaker(seg.Speaker).Name, seg.Text)
	}
	return b.String()
}

func renderMarkdown(s *session.Session) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", s.Title)
	fmt.Fprintf(&b, "*%s · %s · %s*\n\n", s.Started.Format("January 2, 2006"),
		session.Clock(s.Duration), s.SpeakerSummary())
	for _, seg := range s.Segments {
		fmt.Fprintf(&b, "**%s · %s**\n%s\n\n", short(seg.Start), s.Speaker(seg.Speaker).Name, seg.Text)
	}
	return b.String()
}

func renderSRT(s *session.Session) string {
	var b strings.Builder
	for i, seg := range s.Segments {
		start := seg.Start
		end := seg.End
		if end <= start {
			end = start + 2*time.Second
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s: %s\n\n", i+1, stamp(start), stamp(end),
			s.Speaker(seg.Speaker).Name, seg.Text)
	}
	return b.String()
}

func renderVTT(s *session.Session) string {
	var b strings.Builder
	b.WriteString("WEBVTT\n\n")
	for _, seg := range s.Segments {
		start := seg.Start
		end := seg.End
		if end <= start {
			end = start + 2*time.Second
		}
		fmt.Fprintf(&b, "%s --> %s\n<v %s>%s\n\n", stamp(start), stamp(end),
			s.Speaker(seg.Speaker).Name, seg.Text)
	}
	return b.String()
}
