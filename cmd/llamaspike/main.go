// Command llamaspike loads a GGUF through the in-process llama.cpp engine and
// prints corrections for a few sample lines.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"earshot/internal/llm"
)

func main() {
	model := flag.String("model", "", "GGUF")
	threads := flag.Int("threads", 8, "threads")
	backends := flag.String("backends", "", "ggml CPU backend directory (defaults to EARSHOT_LLAMA_BACKENDS)")
	flag.Parse()
	if *backends == "" {
		*backends = os.Getenv("EARSHOT_LLAMA_BACKENDS")
	}
	t := time.Now()
	e, err := llm.New(*model, *threads, *backends)
	if err != nil {
		log.Fatal(err)
	}
	defer e.Close()
	log.Printf("loaded in %v", time.Since(t))
	sys := "You are a careful transcript proofreader. Fix only spelling, grammar, punctuation, and obvious speech-recognition errors. Preserve meaning, names, numbers, time expressions, and technical terms. Do not paraphrase. Return only the corrected text."
	for _, line := range []string{
		"I has went to the store yesterday and buyed two apple.",
		"We was discussing the new audio pipeline and it dont work well.",
		"She dont like when people interrupts her during the presentation.",
		"Their going to the meeting at too oclock.",
	} {
		t := time.Now()
		out, err := e.Generate(sys, line, 80)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("\nIN   %s\nOUT  %s\n(%v)\n", line, out, time.Since(t).Round(time.Millisecond))
	}
}
