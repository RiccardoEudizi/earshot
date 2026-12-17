// Command proofspike runs the proofreading model on sample lines.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"earshot/internal/proofread"
)

func main() {
	modelDir := flag.String("models", "", "model directory")
	runtimeDir := flag.String("runtime", "", "directory with ggml CPU backend libraries")
	lang := flag.String("lang", "en", "language code")
	flag.Parse()
	m := proofread.New(*modelDir, *runtimeDir)
	defer m.Stop()
	lines := []string{
		"lectorini allora. La cosa più bella che mi è mai successa è stato sul treno. che arriva e un controllo mi fa ma lei è Paolo Cannone? Sì. C'è il capoteno che vorrebbe...",
		"Ma dai, ma non è vero, ieri ne avevo trenta, scusa.",
		"Che è una merda.",
		"Scantinati, capito, dove si fanno cose che non si devono.",
		"Su Nintendo Switch 2, il grande calcio, è sempre con te.",
		"She dont like when people interrupts her during the presentation.",
		"Balk podcast.",
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	for _, line := range lines {
		t := time.Now()
		res, err := m.Correct(ctx, line, *lang)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("\nIN   %s\nOUT  %s\nverdict=%v edits=%d time=%v", line, res.Corrected, res.Verdict, res.Edits, time.Since(t).Round(time.Millisecond))
		if res.Reason != "" {
			fmt.Printf(" reason=%s", res.Reason)
		}
		fmt.Println()
	}
}
