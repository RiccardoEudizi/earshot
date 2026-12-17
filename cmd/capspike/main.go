// Command capspike prints the level of system audio and microphone for a
// few seconds, to check the capture backends without the window.
package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"earshot/internal/audio"
	"earshot/internal/capture"
)

func main() {
	which := flag.String("source", "system", "system or mic")
	secs := flag.Int("seconds", 4, "how long to listen")
	flag.Parse()
	kind := capture.System
	if *which == "mic" {
		kind = capture.Mic
	}
	s, err := capture.Open(kind)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Stop()
	fmt.Println("listening to", s.Name)
	deadline := time.After(time.Duration(*secs) * time.Second)
	blocks := 0
	var sum float32
	var max float32
	for {
		select {
		case <-deadline:
			fmt.Printf("blocks=%d avg=%.4f peak=%.4f\n", blocks, sum/float32(blocks+1), max)
			return
		case b, ok := <-s.Frames:
			if !ok {
				return
			}
			blocks++
			r := audio.RMS(b)
			sum += r
			if r > max {
				max = r
			}
			if blocks%5 == 0 {
				fmt.Printf("\rlevel %5.1f%%  ", r*100)
			}
		}
	}
}
