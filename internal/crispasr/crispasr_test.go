package crispasr

import (
	"os"
	"strings"
	"testing"

	"earshot/internal/audio"
)

func TestTranscribeCohereNano(t *testing.T) {
	model := os.Getenv("EARSHOT_CRISPASR_TEST_MODEL")
	wav := os.Getenv("EARSHOT_CRISPASR_TEST_WAV")
	if model == "" || wav == "" {
		t.Skip("set EARSHOT_CRISPASR_TEST_MODEL and EARSHOT_CRISPASR_TEST_WAV to run")
	}
	samples, rate, err := audio.ReadWAV(wav)
	if err != nil {
		t.Fatal(err)
	}
	if rate != 16000 {
		t.Fatalf("expected 16 kHz audio, got %d", rate)
	}
	sess, err := Open(model, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	res, err := sess.Transcribe(samples, "en")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ToLower(res.Text), "ask not") {
		t.Fatalf("unexpected transcript: %q", res.Text)
	}
	if len(res.Words) == 0 {
		t.Fatal("no word timestamps")
	}
	first := res.Words[0]
	if first.Text == "" || first.T1 < first.T0 {
		t.Fatalf("bad first word: %+v", first)
	}
}
