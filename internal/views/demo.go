package views

import (
	"time"

	"earshot/internal/session"
)

func dur(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		panic(err)
	}
	return d
}

// demoSessions is sample material for the design review build. The real
// store takes over once the recorder is wired up.
func demoSessions() []*session.Session {
	now := time.Now()
	today := now.Add(-2*time.Hour - 11*time.Minute)
	yesterday := now.Add(-26 * time.Hour)
	twoDays := now.Add(-49 * time.Hour)
	threeDays := now.Add(-74 * time.Hour)

	mk := func(id, title string, at time.Time, length time.Duration, lang string, speakers []session.Speaker, segs []session.Segment) *session.Session {
		return &session.Session{
			ID: id, Title: title, Started: at, Duration: length, Language: lang,
			Speakers: speakers, Segments: segs,
		}
	}

	team := []session.Speaker{
		{ID: "s1", Name: "Ada", Color: 0},
		{ID: "s2", Name: "Ben", Color: 1},
		{ID: "s3", Name: "Cam", Color: 2},
		{ID: "you", Name: "You", Color: 4},
	}

	design := mk("design-review", "Design review — audio pipeline", today, 47*time.Minute+12*time.Second, "EN", team, []session.Segment{
		{Start: dur("12s"), End: dur("21s"), Speaker: "s1", Text: "Let's start with the capture layer. Are we confident the loopback path holds up when the output device changes mid-session?", Source: "system"},
		{Start: dur("23s"), End: dur("38s"), Speaker: "s2", Text: "It does on WASAPI. Pulse is the one I want to test more — monitor sources come and go when the default sink switches.", Source: "system"},
		{Start: dur("41s"), End: dur("52s"), Speaker: "you", Text: "I can add a device-change watcher that reconnects the stream and keeps writing to the same file, so the timeline stays continuous.", Source: "mic"},
		{Start: dur("55s"), End: dur("1m9s"), Speaker: "s1", Text: "Good. And the transcript should not show a gap for it — just keep the timestamps absolute from the first sample.", Source: "system"},
		{Start: dur("1m12s"), End: dur("1m27s"), Speaker: "s3", Text: "What about diarization on system audio with music in the background? Last time it invented two speakers out of a podcast intro.", Source: "system"},
		{Start: dur("1m30s"), End: dur("1m44s"), Speaker: "s2", Text: "VAD helps, but the real fix is the offline pass. We re-cluster when recording stops and only keep speakers with enough speech.", Source: "system"},
		{Start: dur("1m47s"), End: dur("1m58s"), Speaker: "you", Text: "So live labels are provisional, then. I'll mark them as such in the UI instead of pretending they're final.", Source: "mic"},
		{Start: dur("2m1s"), End: dur("2m19s"), Speaker: "s1", Text: "Yes — a quiet 'refining speakers' state after stop, and the chips update in place. No modal, no blocking.", Source: "system"},
		{Start: dur("2m22s"), End: dur("2m41s"), Speaker: "s3", Text: "The model download is the first impression. Five hundred megabytes is a lot; we need real progress, pause, and a sensible resume.", Source: "system"},
		{Start: dur("2m44s"), End: dur("3m2s"), Speaker: "s2", Text: "Cohere Transcribe 2 Nano on CrispASR runs well ahead of realtime on this machine — around five to ten times. The download is the slowest part by far.", Source: "system"},
		{Start: dur("3m5s"), End: dur("3m18s"), Speaker: "you", Text: "I'll show the download as a first-run screen with the size and what each file does. No hidden progress bars.", Source: "mic"},
		{Start: dur("3m21s"), End: dur("3m39s"), Speaker: "s1", Text: "Perfect. Let's meet again once the capture and transcript are wired end to end. Same time tomorrow?", Source: "system"},
		{Start: dur("3m42s"), End: dur("3m49s"), Speaker: "s2", Text: "Works for me.", Source: "system"},
		{Start: dur("3m50s"), End: dur("3m56s"), Speaker: "s3", Text: "Same here. Bye.", Source: "system"},
	})

	sync := mk("weekly-sync", "Weekly sync", yesterday, 28*time.Minute+40*time.Second, "EN",
		[]session.Speaker{{ID: "s1", Name: "Ada", Color: 0}, {ID: "s2", Name: "Ben", Color: 1}, {ID: "you", Name: "You", Color: 4}},
		[]session.Segment{
			{Start: dur("8s"), End: dur("20s"), Speaker: "s1", Text: "Quick round: what shipped, what slipped, what needs a decision today?", Source: "system"},
			{Start: dur("23s"), End: dur("44s"), Speaker: "you", Text: "Capture is in. The transcript view is next; I want the typography right before we add settings.", Source: "mic"},
			{Start: dur("47s"), End: dur("1m9s"), Speaker: "s2", Text: "Windows loopback is tested on two machines. No driver, no permission dialog. macOS is the remaining unknown.", Source: "system"},
		})

	interview := mk("interview-okafor", "Interview — M. Okafor", yesterday.Add(-3*time.Hour), 52*time.Minute+6*time.Second, "EN",
		[]session.Speaker{{ID: "s1", Name: "M. Okafor", Color: 3}, {ID: "you", Name: "You", Color: 4}},
		[]session.Segment{
			{Start: dur("4s"), End: dur("26s"), Speaker: "s1", Text: "I started with broadcast audio, so the idea of keeping every take searchable felt obvious long before it was practical.", Source: "system"},
			{Start: dur("29s"), End: dur("42s"), Speaker: "you", Text: "And now the models are small enough to run on a laptop. What changed for you?", Source: "mic"},
		})

	standup := mk("standup", "Standup", twoDays, 9*time.Minute+18*time.Second, "EN",
		[]session.Speaker{{ID: "s1", Name: "Ada", Color: 0}, {ID: "s2", Name: "Ben", Color: 1}, {ID: "s3", Name: "Cam", Color: 2}},
		[]session.Segment{
			{Start: dur("2s"), End: dur("15s"), Speaker: "s1", Text: "Yesterday: the store and the session model. Today: the transcript list. No blockers.", Source: "system"},
		})

	podcast := mk("long-now", "Podcast notes — The Long Now", threeDays, 1*time.Hour+12*time.Minute+33*time.Second, "EN",
		[]session.Speaker{{ID: "s1", Name: "Host", Color: 5}, {ID: "s2", Name: "Guest", Color: 6}},
		[]session.Segment{
			{Start: dur("12s"), End: dur("31s"), Speaker: "s1", Text: "The interesting thing about long-lived software is how rarely it is the code that fails first.", Source: "system"},
		})

	return []*session.Session{design, sync, interview, standup, podcast}
}
