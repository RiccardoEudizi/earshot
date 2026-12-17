// Command rectest runs the recorder on a WAV file instead of a device.
package main

import (
	"flag"
	"log"
	"path/filepath"
	"time"

	"earshot/internal/models"
	"earshot/internal/pipeline"
	"earshot/internal/session"
	"earshot/internal/speech"
	"earshot/internal/store"
)

func main() {
	root := flag.String("models", "", "model directory")
	wav := flag.String("wav", "", "system audio WAV")
	dir := flag.String("dir", "/tmp/earshot-rec", "output directory")
	secs := flag.Int("seconds", 12, "how long to record")
	output := flag.String("output", "", "store the session under this user-data directory")
	flag.Parse()

	eng, err := speech.New(models.Resolve(*root), 4)
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()

	var (
		segs     []session.Segment
		speakers []session.Speaker
	)
	done := make(chan struct{}, 1)
	rec, err := pipeline.Start(pipeline.Options{
		Dir:        *dir,
		Engine:     eng,
		VADModel:   models.Resolve(*root).VAD,
		System:     true,
		SystemFile: *wav,
		Threshold:  0.5,
		Refine:     true,
	}, pipeline.Hooks{
		OnSegment: func(seg session.Segment, sp session.Speaker) {
			log.Printf("%6.1fs  %-9s %s", seg.Start.Seconds(), sp.Name, seg.Text)
			segs = append(segs, seg)
			found := false
			for _, s := range speakers {
				if s.ID == sp.ID {
					found = true
				}
			}
			if !found {
				speakers = append(speakers, sp)
			}
		},
		OnStatus: func(s string) { log.Printf("status: %s", s) },
		OnRefined: func(refined []session.Segment, refSpeakers []session.Speaker) {
			segs = refined
			speakers = refSpeakers
			log.Printf("refined: %d segments, speakers %v", len(segs), speakers)
			for _, s := range segs {
				name := s.Speaker
				for _, sp := range speakers {
					if sp.ID == s.Speaker {
						name = sp.Name
					}
				}
				log.Printf("  %6.2f–%6.2f %-10s %s", s.Start.Seconds(), s.End.Seconds(), name, s.Text)
			}
		},
		OnDone: func() {
			select {
			case done <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	time.Sleep(time.Duration(*secs) * time.Second)
	rec.Stop()
	select {
	case <-done:
	case <-time.After(2 * time.Minute):
		log.Fatal("timed out waiting for the offline pass")
	}
	if *output != "" {
		st, err := store.New(filepath.Join(*output, "sessions"))
		if err != nil {
			log.Fatal(err)
		}
		sess := &session.Session{
			ID:       "rec-" + time.Now().Format("150405"),
			Title:    "Imported recording",
			Started:  time.Now().Add(-time.Duration(*secs) * time.Second),
			Duration: time.Duration(*secs) * time.Second,
			Language: "auto",
			Audio:    filepath.Join(*dir, "mix.wav"),
			Speakers: speakers,
			Segments: segs,
		}
		if err := st.Save(sess); err != nil {
			log.Fatal(err)
		}
		log.Printf("saved %s", st.Dir(sess.ID))
	}
}
