// Command spike checks the speech pipeline without the window: it decodes a
// WAV with Cohere Transcribe 2 Nano through CrispASR, and optionally runs
// speaker diarization.
package main

import (
	"flag"
	"log"
	"strings"
	"time"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"earshot/internal/audio"
	"earshot/internal/models"
	"earshot/internal/speech"
)

func main() {
	root := flag.String("models", "", "directory with the model set")
	wav := flag.String("wav", "", "WAV to transcribe")
	threads := flag.Int("threads", 4, "inference threads")
	diarize := flag.Bool("diarize", false, "run speaker diarization")
	numSpeakers := flag.Int("speakers", 0, "known speaker count, 0 to detect")
	threshold := flag.Float64("threshold", 0.5, "diarization threshold")
	provider := flag.String("provider", "cpu", "execution provider")
	runs := flag.Int("runs", 1, "timed decodes")
	warm := flag.Bool("warm", true, "run a warm-up before timing")
	trim := flag.Bool("trim", false, "trim leading and trailing silence")
	vadOnly := flag.Bool("vad", false, "print VAD segments and exit")
	flag.Parse()
	if *root == "" || *wav == "" {
		flag.Usage()
		return
	}

	wave := sherpa.ReadWave(*wav)
	if wave == nil {
		log.Fatalf("cannot read %s", *wav)
	}
	log.Printf("wave: %d samples, %d Hz, %.1fs", len(wave.Samples), wave.SampleRate, float64(len(wave.Samples))/float64(wave.SampleRate))

	samples := wave.Samples
	if wave.SampleRate != 16000 {
		samples = audio.Resample(samples, wave.SampleRate, 16000)
	}

	if *vadOnly {
		seg, err := speech.NewSegmenter(models.Resolve(*root).VAD)
		if err != nil {
			log.Fatal(err)
		}
		defer seg.Close()
		var segs []speech.Segment
		for i := 0; i < len(samples); i += 1600 {
			end := i + 1600
			if end > len(samples) {
				end = len(samples)
			}
			segs = append(segs, seg.Push(samples[i:end])...)
		}
		segs = append(segs, seg.Flush()...)
		log.Printf("VAD: %d segments", len(segs))
		for _, s := range segs {
			log.Printf("  start %.2fs  end %.2fs  (%d samples)", float64(s.Start)/16000, float64(s.Start+int64(len(s.Samples)))/16000, len(s.Samples))
		}
		return
	}

	t0 := time.Now()
	engine, err := speech.NewWith(models.Resolve(*root), *threads, *provider)
	if err != nil {
		log.Fatal(err)
	}
	defer engine.Close()
	log.Printf("engine loaded in %v", time.Since(t0))

	if *trim {
		n := len(samples)
		samples = audio.Trim(samples, 16000)
		log.Printf("trimmed %d -> %d samples (%.1fs -> %.1fs)", n, len(samples), float64(n)/16000, float64(len(samples))/16000)
	}
	if *warm {
		engine.Warmup()
	}
	var res speech.Transcript
	for r := 0; r < *runs; r++ {
		t1 := time.Now()
		res = engine.Transcribe(samples)
		log.Printf("run %d: decoded in %v (RTF %.3f)", r+1, time.Since(t1), time.Since(t1).Seconds()/(float64(len(samples))/16000))
	}
	log.Printf("text: %s", strings.TrimSpace(res.Text))
	log.Printf("words: %d", len(res.Words))
	if len(res.Words) > 0 {
		log.Printf("first/last word: %.2f / %.2f", res.Words[0].Start, res.Words[len(res.Words)-1].End)
	}

	if *diarize {
		t2 := time.Now()
		turns := engine.Diarize(samples, *numSpeakers, float32(*threshold))
		log.Printf("diarized in %v: %d turns", time.Since(t2), len(turns))
		for _, t := range turns {
			log.Printf("  %.2f–%.2f speaker %d", t.Start, t.End, t.Speaker)
		}
	}
}
