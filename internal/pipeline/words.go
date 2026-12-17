package pipeline

import (
	"strings"
	"time"

	"earshot/internal/session"
	"earshot/internal/speech"
)

// wordsFromResult turns the engine's words into transcript words. Cohere
// Transcribe's timestamp heads report word times directly.
func wordsFromResult(res speech.Transcript, offset time.Duration) []session.Word {
	if len(res.Words) == 0 {
		return nil
	}
	at := func(t float32) time.Duration {
		return offset + time.Duration(float64(t)*float64(time.Second))
	}
	words := make([]session.Word, 0, len(res.Words))
	for _, w := range res.Words {
		text := tidyPunctuation(strings.TrimSpace(w.Text))
		if text == "" {
			continue
		}
		start, end := at(w.Start), at(w.End)
		if end <= start {
			end = start + 220*time.Millisecond
		}
		words = append(words, session.Word{Text: text, Start: start, End: end})
	}
	return words
}

func tidyPunctuation(s string) string {
	s = strings.ReplaceAll(s, " ,", ",")
	s = strings.ReplaceAll(s, " .", ".")
	s = strings.ReplaceAll(s, " ?", "?")
	s = strings.ReplaceAll(s, " !", "!")
	s = strings.ReplaceAll(s, " ;", ";")
	s = strings.ReplaceAll(s, " :", ":")
	return strings.TrimSpace(s)
}

// joinWords renders words as a sentence.
func joinWords(words []session.Word) string {
	var b strings.Builder
	for _, w := range words {
		if b.Len() > 0 && !strings.HasPrefix(w.Text, "'") {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
	}
	return tidyPunctuation(b.String())
}
