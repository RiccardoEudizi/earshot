// Command embbench times CAM++ embeddings on sliding windows.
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
	win := flag.Float64("win", 1.5, "window seconds")
	hop := flag.Float64("hop", 0.75, "hop seconds")
	flag.Parse()
	s, rate, err := audio.ReadWAV(*wav)
	if err != nil {
		log.Fatal(err)
	}
	if rate != 16000 {
		s = audio.Resample(s, rate, 16000)
	}
	eng, err := speech.New(models.Resolve(*root), 4)
	if err != nil {
		log.Fatal(err)
	}
	defer eng.Close()
	w := int(*win * 16000)
	h := int(*hop * 16000)
	t := time.Now()
	n := 0
	for off := 0; off+w <= len(s); off += h {
		_ = eng.Embedding(s[off : off+w])
		n++
	}
	log.Printf("%d windows in %v (%.3f ms/window)", n, time.Since(t), float64(time.Since(t).Milliseconds())/float64(n))
}
