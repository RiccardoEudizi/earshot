// Package pipeline records sources, cuts utterances and turns them into
// transcript rows on the device.
package pipeline

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"earshot/internal/audio"
	"earshot/internal/capture"
	"earshot/internal/session"
	"earshot/internal/speech"
)

// Options configure a recording.
type Options struct {
	Dir         string
	Engine      *speech.Engine
	VADModel    string
	System      bool
	Mic         bool
	SystemFile  string // dev: read system audio from a WAV instead
	MaxSpeakers int
	Threshold   float32
	Refine      bool
}

// Hooks receive what the recorder finds. They are called from background
// goroutines; marshal to the UI thread in the caller.
type Hooks struct {
	OnSegment func(seg session.Segment, speaker session.Speaker)
	OnLevel   func(kind capture.Kind, level float32)
	OnStatus  func(status string)
	OnRefined func(segments []session.Segment, speakers []session.Speaker)
	OnDone    func()
	OnBusy    func(busy bool)
}

// Recorder is one live recording.
type Recorder struct {
	opts  Options
	hooks Hooks

	sys, mic       *capture.Stream
	sysWAV, micWAV *audio.WAVWriter
	sysSeg, micSeg *speech.Segmenter

	jobs     chan job
	wg       sync.WaitGroup
	workDone chan struct{}
	once     sync.Once

	speakers *speakerSet
	levelMu  sync.Mutex
	lastLvl  [2]time.Time

	mu   sync.Mutex
	segs []session.Segment
}

type job struct {
	kind    capture.Kind
	start   time.Duration
	samples []float32
}

// Start opens the sources and begins transcribing.
func Start(opts Options, hooks Hooks) (*Recorder, error) {
	if opts.Engine == nil {
		return nil, fmt.Errorf("pipeline: no engine")
	}
	if !opts.System && !opts.Mic {
		return nil, fmt.Errorf("pipeline: no source")
	}
	if err := os.MkdirAll(opts.Dir, 0o755); err != nil {
		return nil, err
	}
	r := &Recorder{
		opts:     opts,
		hooks:    hooks,
		jobs:     make(chan job, 8),
		workDone: make(chan struct{}),
		speakers: newSpeakerSet(),
	}

	if opts.System {
		var err error
		if opts.SystemFile != "" {
			r.sys, err = capture.OpenFile(opts.SystemFile)
		} else {
			r.sys, err = capture.Open(capture.System)
		}
		if err != nil {
			if !opts.Mic {
				return nil, err
			}
			r.sys = nil
			if hooks.OnStatus != nil {
				hooks.OnStatus("system audio unavailable")
			}
		} else {
			if r.sysSeg, err = speech.NewSegmenter(opts.VADModel); err != nil {
				r.sys.Stop()
				return nil, err
			}
			if r.sysWAV, err = audio.NewWAVWriter(filepath.Join(opts.Dir, "system.wav"), 16000); err != nil {
				r.sys.Stop()
				return nil, err
			}
		}
	}
	if opts.Mic {
		var err error
		r.mic, err = capture.Open(capture.Mic)
		if err != nil {
			if r.sys == nil {
				return nil, err
			}
			r.mic = nil
			if hooks.OnStatus != nil {
				hooks.OnStatus("microphone unavailable")
			}
		} else {
			if r.micSeg, err = speech.NewSegmenter(opts.VADModel); err != nil {
				r.stopSources()
				return nil, err
			}
			if r.micWAV, err = audio.NewWAVWriter(filepath.Join(opts.Dir, "mic.wav"), 16000); err != nil {
				r.stopSources()
				return nil, err
			}
		}
	}

	go r.work()
	if r.sys != nil {
		r.wg.Add(1)
		go r.pump(capture.System, r.sys, r.sysSeg, r.sysWAV)
	}
	if r.mic != nil {
		r.wg.Add(1)
		go r.pump(capture.Mic, r.mic, r.micSeg, r.micWAV)
	}
	if hooks.OnStatus != nil {
		hooks.OnStatus("listening")
	}
	return r, nil
}

func (r *Recorder) pump(kind capture.Kind, s *capture.Stream, seg *speech.Segmenter, wav *audio.WAVWriter) {
	defer r.wg.Done()
	defer func() {
		for _, part := range seg.Flush() {
			r.enqueue(kind, part)
		}
		seg.Close()
		wav.Close()
	}()
	for frame := range s.Frames {
		if len(frame) == 0 {
			continue
		}
		_ = wav.Write(frame)
		r.level(kind, audio.RMS(frame))
		for _, part := range seg.Push(frame) {
			r.enqueue(kind, part)
		}
	}
}

func (r *Recorder) level(kind capture.Kind, v float32) {
	if r.hooks.OnLevel == nil {
		return
	}
	// About 20 updates a second per source is plenty for a meter.
	slot := 0
	if kind == capture.Mic {
		slot = 1
	}
	r.levelMu.Lock()
	now := time.Now()
	if now.Sub(r.lastLvl[slot]) < 40*time.Millisecond {
		r.levelMu.Unlock()
		return
	}
	r.lastLvl[slot] = now
	r.levelMu.Unlock()
	if v < 0.9 {
		v = float32(float64(v) * 1.8)
	}
	r.hooks.OnLevel(kind, min(v, 1))
}

func (r *Recorder) enqueue(kind capture.Kind, part speech.Segment) {
	start := time.Duration(float64(part.Start) / 16000 * float64(time.Second))
	select {
	case r.jobs <- job{kind: kind, start: start, samples: part.Samples}:
	default:
		// The transcriber is behind. Drop the oldest queued piece rather
		// than block the audio callback.
		select {
		case <-r.jobs:
		default:
		}
		select {
		case r.jobs <- job{kind: kind, start: start, samples: part.Samples}:
		default:
		}
	}
}

func (r *Recorder) work() {
	defer close(r.workDone)
	for j := range r.jobs {
		samples, lead := audio.TrimOffset(j.samples, 16000)
		base := j.start + lead
		if r.hooks.OnBusy != nil {
			r.hooks.OnBusy(true)
		}
		res := r.opts.Engine.Transcribe(samples)
		if res.Text == "" && len(j.samples) > 16000/2 {
			// The first inference after loading can come back empty; one
			// short retry covers a cold engine.
			time.Sleep(60 * time.Millisecond)
			res = r.opts.Engine.Transcribe(samples)
		}
		if res.Text == "" {
			if r.hooks.OnBusy != nil {
				r.hooks.OnBusy(false)
			}
			continue
		}
		dur := time.Duration(float64(len(samples)) / 16000 * float64(time.Second))
		sp := session.Speaker{
			ID: "sp1", Name: "Speaker 1", Color: 1,
		}
		if j.kind == capture.Mic {
			sp = session.Speaker{ID: "you", Name: "You", Color: 4}
		} else {
			var emb []float32
			if dur >= time.Second {
				emb = r.opts.Engine.Embedding(samples)
			}
			sp = r.speakers.assign(emb, dur)
		}
		seg := session.Segment{
			Start:   base,
			End:     base + dur,
			Speaker: sp.ID,
			Text:    res.Text,
			Source:  sourceName(j.kind),
			Words:   wordsFromResult(res, base),
		}
		r.mu.Lock()
		r.segs = append(r.segs, seg)
		r.mu.Unlock()
		if r.hooks.OnBusy != nil {
			r.hooks.OnBusy(false)
		}
		if r.hooks.OnSegment != nil {
			r.hooks.OnSegment(seg, sp)
		}
	}
}

// Stop ends the recording and refines the speakers offline. It returns at
// once; OnRefined runs when the pass is done.
func (r *Recorder) Stop() {
	r.once.Do(func() {
		if r.hooks.OnStatus != nil {
			r.hooks.OnStatus("finishing")
		}
		r.stopSources()
		r.wg.Wait()
		close(r.jobs)
		go func() {
			<-r.workDone
			r.mix()
			r.refine()
			if r.hooks.OnDone != nil {
				r.hooks.OnDone()
			}
			if r.hooks.OnStatus != nil {
				r.hooks.OnStatus("done")
			}
		}()
	})
}

func (r *Recorder) stopSources() {
	if r.sys != nil {
		r.sys.Stop()
		r.sys = nil
	}
	if r.mic != nil {
		r.mic.Stop()
		r.mic = nil
	}
}

// mix makes one playable file from the source channels.
func (r *Recorder) mix() {
	sysPath := filepath.Join(r.opts.Dir, "system.wav")
	micPath := filepath.Join(r.opts.Dir, "mic.wav")
	outPath := filepath.Join(r.opts.Dir, "mix.wav")
	switch {
	case fileExists(sysPath) && fileExists(micPath):
		_ = audio.MixWAV(sysPath, micPath, outPath)
	case fileExists(sysPath):
		_ = copyFile(sysPath, outPath)
	case fileExists(micPath):
		_ = copyFile(micPath, outPath)
	}
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Size() > 44
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

func (r *Recorder) refine() {
	if !r.opts.Refine || r.sysWAV == nil || r.opts.Engine == nil {
		return
	}
	samples, ok := loadSystemAudio(r.opts.Dir)
	if !ok {
		return
	}
	r.mu.Lock()
	segs := append([]session.Segment(nil), r.segs...)
	r.mu.Unlock()
	out, list := refineSegments(r.opts.Engine, samples, r.opts.MaxSpeakers, r.opts.Threshold, segs, nil)
	if len(out) > 0 && r.hooks.OnRefined != nil {
		r.hooks.OnRefined(out, list)
	}
}

// Refine re-runs the offline speaker pass on a finished recording. dir is
// the session directory with its system.wav; segs are its transcript rows.
// prev is the current speaker list: names the user gave survive when the
// same speaker ID comes back.
func Refine(dir string, engine *speech.Engine, maxSpeakers int, threshold float32, segs []session.Segment, prev []session.Speaker) ([]session.Segment, []session.Speaker, error) {
	if engine == nil {
		return nil, nil, fmt.Errorf("pipeline: no engine")
	}
	samples, ok := loadSystemAudio(dir)
	if !ok {
		return nil, nil, fmt.Errorf("no system audio to refine")
	}
	out, list := refineSegments(engine, samples, maxSpeakers, threshold, segs, prev)
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("no speaker turns found")
	}
	return out, list, nil
}

// loadSystemAudio reads the system channel of a recording. The diarizer
// only hears that channel; the microphone is always "You".
func loadSystemAudio(dir string) ([]float32, bool) {
	samples, rate, err := audio.ReadWAV(filepath.Join(dir, "system.wav"))
	if err != nil || len(samples) < 16000*5 {
		return nil, false
	}
	if rate != 16000 {
		samples = audio.Resample(samples, rate, 16000)
	}
	return samples, true
}

func refineSegments(engine *speech.Engine, samples []float32, maxSpeakers int, threshold float32, segs []session.Segment, prev []session.Speaker) ([]session.Segment, []session.Speaker) {
	// Diarization cost grows linearly. Past a few minutes, the first
	// window identifies the voices well enough; the remaining segments are
	// mapped by the online speaker labels instead of a full slow pass.
	diarSamples := samples
	prefixDur := time.Duration(len(samples)) * time.Second / 16000
	if limit := diarizeLimit(); limit > 0 && prefixDur > limit {
		n := int(limit.Seconds() * 16000)
		diarSamples = samples[:n]
		prefixDur = limit
	}
	turns := engine.Diarize(diarSamples, maxSpeakers, threshold)
	if len(turns) == 0 {
		return nil, nil
	}

	prevByID := make(map[string]session.Speaker, len(prev))
	for _, sp := range prev {
		prevByID[sp.ID] = sp
	}

	// Number the diarized speakers by first appearance and give them the
	// palette colors after "You".
	order := make([]int, 0, 8)
	for _, t := range turns {
		found := false
		for _, id := range order {
			if id == t.Speaker {
				found = true
				break
			}
		}
		if !found {
			order = append(order, t.Speaker)
		}
	}
	names := map[int]session.Speaker{}
	for i, id := range order {
		color := i
		if color >= 4 {
			color++
		}
		names[id] = session.Speaker{
			ID:    fmt.Sprintf("d%d", i+1),
			Name:  fmt.Sprintf("Speaker %d", i+1),
			Color: color,
		}
	}

	// Map the live speaker clusters onto the diarized voices using the
	// rows inside the diarized prefix. The rest of a long session then
	// keeps consistent names without a second slow pass.
	onlineMap := map[string]string{}
	if prefixDur < time.Duration(len(samples))*time.Second/16000 {
		votes := map[string]map[string]int{}
		for _, seg := range segs {
			if seg.Source != "system" || seg.End > prefixDur {
				continue
			}
			best, bestOverlap := -1, time.Duration(0)
			for _, t := range turns {
				ts := time.Duration(float64(t.Start) * float64(time.Second))
				te := time.Duration(float64(t.End) * float64(time.Second))
				overlap := min(seg.End, te) - max(seg.Start, ts)
				if overlap > bestOverlap {
					bestOverlap = overlap
					best = t.Speaker
				}
			}
			if best >= 0 && bestOverlap > 0 {
				if votes[seg.Speaker] == nil {
					votes[seg.Speaker] = map[string]int{}
				}
				votes[seg.Speaker][names[best].ID]++
			}
		}
		for online, counts := range votes {
			bestID, bestN := "", 0
			for id, n := range counts {
				if n > bestN {
					bestID, bestN = id, n
				}
			}
			if bestID != "" {
				onlineMap[online] = bestID
			}
		}
	}

	out := make([]session.Segment, 0, len(segs))
	for _, seg := range segs {
		if seg.Source != "system" {
			out = append(out, seg)
			continue
		}
		if seg.End > prefixDur {
			if id, ok := onlineMap[seg.Speaker]; ok {
				seg.Speaker = id
			}
			out = append(out, seg)
			continue
		}
		// A proofread row keeps its corrected text: splitting it at word
		// boundaries would replace it with the raw recognizer output.
		if len(seg.Words) > 0 && !seg.Corrected {
			out = append(out, splitWords(seg, turns, names)...)
			continue
		}
		// Older sessions have no word timings: keep the dominant turn.
		best, bestOverlap := -1, time.Duration(0)
		for _, t := range turns {
			ts := time.Duration(float64(t.Start) * float64(time.Second))
			te := time.Duration(float64(t.End) * float64(time.Second))
			overlap := min(seg.End, te) - max(seg.Start, ts)
			if overlap > bestOverlap {
				bestOverlap = overlap
				best = t.Speaker
			}
		}
		if best >= 0 && bestOverlap > 0 {
			seg.Speaker = names[best].ID
		}
		out = append(out, seg)
	}

	out = append(out, recoverTurns(engine, diarSamples, turns, names, out)...)

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start == out[j].Start {
			return out[i].Source < out[j].Source
		}
		return out[i].Start < out[j].Start
	})
	out = mergeAdjacent(out)
	out = mergeShortTails(out)

	seen := map[string]bool{}
	list := make([]session.Speaker, 0, len(names)+1)
	for _, seg := range out {
		if seen[seg.Speaker] {
			continue
		}
		seen[seg.Speaker] = true
		if seg.Speaker == "you" {
			sp := session.Speaker{ID: "you", Name: "You", Color: 4}
			if old, ok := prevByID["you"]; ok {
				sp.Name, sp.Color = old.Name, old.Color
			}
			list = append(list, sp)
			continue
		}
		found := false
		for _, sp := range names {
			if sp.ID == seg.Speaker {
				if old, ok := prevByID[sp.ID]; ok {
					sp.Name, sp.Color = old.Name, old.Color
				}
				list = append(list, sp)
				found = true
				break
			}
		}
		if !found {
			n := len(names) + len(list) + 1
			color := n
			if color >= 4 {
				color++
			}
			sp := session.Speaker{
				ID:    seg.Speaker,
				Name:  fmt.Sprintf("Speaker %d", n),
				Color: color,
			}
			if old, ok := prevByID[sp.ID]; ok {
				sp.Name, sp.Color = old.Name, old.Color
			}
			list = append(list, sp)
		}
	}

	return out, list
}

// recoverTurns transcribes a diarized turn the live pass skipped. A
// recognizer given a segment with two voices may drop one of them; this
// gives the missing speaker its own listen.
func recoverTurns(engine *speech.Engine, samples []float32, turns []speech.Turn, names map[int]session.Speaker, segs []session.Segment) []session.Segment {
	var out []session.Segment
	recovered := 0
	for _, t := range turns {
		if recovered >= 6 || t.End-t.Start < 1.0 || turnHasWords(segs, t) || !turnInSegments(segs, t) {
			continue
		}
		recovered++
		start := t.Start - 0.08
		if start < 0 {
			start = 0
		}
		end := t.End + 0.08
		if maxSample := float32(len(samples)) / 16000; end > maxSample {
			end = maxSample
		}
		a, b := int(start*16000), int(end*16000)
		if a < 0 || b > len(samples) || b-a < 16000/4 {
			continue
		}
		res := engine.Transcribe(samples[a:b])
		if res.Text == "" {
			continue
		}
		sp, ok := names[t.Speaker]
		if !ok {
			continue
		}
		base := time.Duration(float64(start) * float64(time.Second))
		out = append(out, session.Segment{
			Start:   base,
			End:     time.Duration(float64(end) * float64(time.Second)),
			Speaker: sp.ID,
			Text:    res.Text,
			Source:  "system",
			Words:   wordsFromResult(res, base),
		})
	}
	return out
}

func turnInSegments(segs []session.Segment, t speech.Turn) bool {
	for _, seg := range segs {
		if seg.Source != "system" {
			continue
		}
		ss := float32(seg.Start) / float32(time.Second)
		se := float32(seg.End) / float32(time.Second)
		if min(se, t.End)-max(ss, t.Start) > 0.5 {
			return true
		}
	}
	return false
}

func turnHasWords(segs []session.Segment, t speech.Turn) bool {
	for _, seg := range segs {
		if seg.Source != "system" {
			continue
		}
		for _, w := range seg.Words {
			mid := float32(w.Start+w.End) / 2 / float32(time.Second)
			if mid >= t.Start && mid <= t.End {
				return true
			}
		}
	}
	return false
}

// splitWords cuts a transcript row at the diarization turn boundaries.
// A VAD segment can contain "yes, I agree" from one speaker and the start
// of the next speaker's reply; their words have different turns.
func splitWords(seg session.Segment, turns []speech.Turn, names map[int]session.Speaker) []session.Segment {
	var (
		out     []session.Segment
		group   []session.Word
		speaker = seg.Speaker
	)
	flush := func() {
		if len(group) == 0 {
			return
		}
		part := seg
		part.Start = group[0].Start
		part.End = group[len(group)-1].End
		part.Speaker = speaker
		part.Words = append([]session.Word(nil), group...)
		if text := joinWords(group); text != "" {
			part.Text = text
		}
		out = append(out, part)
		group = group[:0]
	}
	ids := make([]string, len(seg.Words))
	for i, w := range seg.Words {
		ids[i] = speaker
		if turn, ok := turnForWord(w, turns); ok {
			ids[i] = names[turn].ID
		}
	}
	// A noisy diarization turn often covers only a word or two inside one
	// continuous reply. Keep a speaker change only when it lasts a few
	// words; otherwise absorb it into the surrounding voice.
	smoothSpeakerRuns(ids, 3)
	for i, w := range seg.Words {
		id := ids[i]
		if len(group) > 0 && id != speaker {
			flush()
		}
		speaker = id
		group = append(group, w)
	}
	flush()
	if len(out) == 0 {
		return []session.Segment{seg}
	}
	return out
}

// smoothSpeakerRuns rewrites short runs that sit between the same speaker
// on both sides. The first and last runs are left alone.
func smoothSpeakerRuns(ids []string, min int) {
	if min < 2 {
		min = 2
	}
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(ids); {
			j := i + 1
			for j < len(ids) && ids[j] == ids[i] {
				j++
			}
			if j-i < min && i > 0 && j < len(ids) && ids[i-1] == ids[j] {
				for k := i; k < j; k++ {
					ids[k] = ids[i-1]
				}
				changed = true
			}
			i = j
		}
	}
}

// turnForWord picks the diarization turn covering the word, or the nearest
// one within two seconds when the word sits in a gap.
func turnForWord(w session.Word, turns []speech.Turn) (int, bool) {
	ws := float32(w.Start) / float32(time.Second)
	we := float32(w.End) / float32(time.Second)
	best, bestOverlap := 0, float32(0)
	var bestTurn speech.Turn
	for _, t := range turns {
		ov := min(we, t.End) - max(ws, t.Start)
		switch {
		case ov > bestOverlap:
			bestOverlap, best, bestTurn = ov, t.Speaker, t
		case ov == bestOverlap && ov > 0:
			// A short overlap is a speaker transition: the newer turn is
			// the voice that continues. A long overlap is simultaneous
			// speech, where the dominant (longer) turn should keep the
			// words together.
			shared := min(t.End, bestTurn.End) - max(t.Start, bestTurn.Start)
			pick := false
			if shared <= 0.6 {
				pick = t.Start > bestTurn.Start
			} else {
				pick = t.End-t.Start > bestTurn.End-bestTurn.Start
			}
			if pick {
				best, bestTurn = t.Speaker, t
			}
		}
	}
	if bestOverlap > 0 {
		return best, true
	}
	mid := (ws + we) / 2
	nearest, bestDist := 0, float32(1<<30)
	for _, t := range turns {
		var d float32
		switch {
		case mid < t.Start:
			d = t.Start - mid
		case mid > t.End:
			d = mid - t.End
		}
		if d < bestDist {
			bestDist, nearest = d, t.Speaker
		}
	}
	if bestDist <= 2 {
		return nearest, true
	}
	return 0, false
}

// mergeAdjacent joins consecutive rows of one speaker when the gap is
// short, so splitting at turns does not produce one row per word.
func mergeAdjacent(segs []session.Segment) []session.Segment {
	out := make([]session.Segment, 0, len(segs))
	for _, s := range segs {
		if n := len(out); n > 0 {
			last := &out[n-1]
			if last.Speaker == s.Speaker && last.Source == s.Source &&
				!last.Corrected && !s.Corrected &&
				s.Start >= last.Start && s.Start-last.End <= 1000*time.Millisecond {
				if s.End > last.End {
					last.End = s.End
				}
				if s.Text != "" {
					if last.Text == "" {
						last.Text = s.Text
					} else {
						last.Text = tidyPunctuation(last.Text + " " + s.Text)
					}
				}
				last.Words = append(last.Words, s.Words...)
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// mergeShortTails folds a one-to-three-word fragment with no final
// punctuation into the row that follows it. Diarization often cuts the
// first words of a reply into their own tiny row; the next row is the rest
// of the same sentence.
func mergeShortTails(segs []session.Segment) []session.Segment {
	out := make([]session.Segment, 0, len(segs))
	for i := 0; i < len(segs); i++ {
		s := segs[i]
		if i+1 < len(segs) {
			next := segs[i+1]
			short := len(strings.Fields(s.Text)) <= 3 && s.End-s.Start <= 1200*time.Millisecond
			gap := next.Start - s.End
			close := gap >= -10*time.Millisecond && gap <= 400*time.Millisecond
			sameVoice := !next.Corrected || s.Speaker == next.Speaker
			if short && close && sameVoice && s.Source == next.Source && !endsSentence(s.Text) {
				next.Start = s.Start
				next.Words = append(append([]session.Word(nil), s.Words...), next.Words...)
				if s.Text != "" {
					next.Text = tidyPunctuation(s.Text + " " + next.Text)
					if next.Corrected && next.Original != "" {
						next.Original = tidyPunctuation(s.Text + " " + next.Original)
					}
				}
				out = append(out, next)
				i++
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

func endsSentence(s string) bool {
	var last rune
	for _, r := range strings.TrimSpace(s) {
		last = r
	}
	switch last {
	case '.', '!', '?', '…':
		return true
	}
	return false
}

// diarizeLimit is how much audio goes to pyannote. 0 means everything;
// EARSHOT_DIAR_SECONDS overrides it.
func diarizeLimit() time.Duration {
	if v := os.Getenv("EARSHOT_DIAR_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	return 180 * time.Second
}

func sourceName(k capture.Kind) string {
	if k == capture.Mic {
		return "mic"
	}
	return "system"
}

// ---------- online speakers ----------

type speakerSet struct {
	mu      sync.Mutex
	list    []session.Speaker
	cents   [][]float32
	weights []float32
	last    session.Speaker
}

func newSpeakerSet() *speakerSet { return &speakerSet{} }

const (
	speakerThreshold = 0.68
	speakerMargin    = 0.04
)

func (s *speakerSet) assign(emb []float32, dur time.Duration) session.Speaker {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(emb) == 0 {
		if s.last.ID != "" {
			return s.last
		}
		if len(s.list) == 0 {
			s.add(nil)
		}
		s.last = s.list[0]
		return s.last
	}

	best, bestScore := -1, float32(-2)
	second := float32(-2)
	for i, c := range s.cents {
		if c == nil {
			continue
		}
		sc := speech.Cosine(emb, c)
		if sc > bestScore {
			second = bestScore
			best, bestScore = i, sc
		} else if sc > second {
			second = sc
		}
	}
	confident := bestScore >= speakerThreshold && (second < 0 || bestScore-second >= speakerMargin)
	if best >= 0 && confident {
		w := float32(dur.Seconds())
		if w < 0.5 {
			w = 0.5
		} else if w > 5 {
			w = 5
		}
		n := s.weights[best]
		c := s.cents[best]
		for i := range c {
			c[i] = (c[i]*n + emb[i]*w) / (n + w)
		}
		normalizeVector(c)
		s.weights[best] = n + w
		s.last = s.list[best]
		return s.last
	}
	if len(s.list) >= 8 && best >= 0 {
		s.last = s.list[best]
		return s.last
	}
	sp := s.add(emb)
	s.last = sp
	return sp
}

func (s *speakerSet) add(emb []float32) session.Speaker {
	n := len(s.list)
	color := n + 1
	if color >= 4 {
		color++
	}
	sp := session.Speaker{
		ID:    fmt.Sprintf("sp%d", n+1),
		Name:  fmt.Sprintf("Speaker %d", n+1),
		Color: color,
	}
	s.list = append(s.list, sp)
	s.cents = append(s.cents, append([]float32(nil), emb...))
	s.weights = append(s.weights, 1)
	return sp
}

func normalizeVector(v []float32) {
	var n float32
	for _, x := range v {
		n += x * x
	}
	if n == 0 {
		return
	}
	n = float32(math.Sqrt(float64(n)))
	for i := range v {
		v[i] /= n
	}
}
