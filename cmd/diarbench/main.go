// Command diarbench times offline diarization on a WAV.
package main

import (
	"flag"
	"log"
	"time"

	"earshot/internal/audio"
	"earshot/internal/models"
	"earshot/internal/speech"
)

func main() {
	root := flag.String("models", "", "model dir")
	wav := flag.String("wav", "", "16 kHz wav")
	threads := flag.Int("threads", 4, "threads")
	flag.Parse()
	samples, rate, err := audio.ReadWAV(*wav)
	if err != nil {
		log.Fatal(err)
	}
	if rate != 16000 {
		samples = audio.Resample(samples, rate, 16000)
	}
	t0 := time.Now()
	eng, err := speech.New(models.Resolve(*root), *threads)
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()
	log.Printf("engine %v, audio %.1fs", time.Since(t0), float64(len(samples))/16000)
	t1 := time.Now()
	turns := eng.Diarize(samples, 0, 0.5)
	log.Printf("diarize %v (%.3f RTF), %d turns", time.Since(t1), time.Since(t1).Seconds()/(float64(len(samples))/16000), len(turns))
}
