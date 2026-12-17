package proofread

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"earshot/internal/session"
)

// Verdict is what the guardrail decided about a model correction.
type Verdict int

const (
	Unchanged Verdict = iota
	Accepted
	Rejected
)

// Result is one line's proofreading outcome.
type Result struct {
	Original  string
	Corrected string
	Verdict   Verdict
	Edits     int
	Reason    string
}

// Changed reports whether the accepted text differs from the original.
func (r Result) Changed() bool {
	return r.Verdict == Accepted && r.Corrected != r.Original
}

func systemPrompt(lang string) string {
	s := "You are a strict transcript proofreader. Correct only misspelled, ungrammatical, or clearly misheard words, plus punctuation and capitalization. Keep every word in the same order: do not add, remove, move, shorten, merge, or paraphrase words, including fillers. Never replace a word with a different word or a synonym. If a word is already understandable, leave it exactly as it is. If the only way to improve the line is to rewrite it, return it unchanged. Return only the corrected text, with no quotes and no explanation."
	if lang != "" && lang != "auto" {
		s += " The line is in " + session.LanguageName(lang) + "; keep it in that language."
	}
	return s
}

func maxTokens(text string) int {
	n := len(strings.Fields(text))
	t := n*2 + 32
	if t < 48 {
		t = 48
	}
	if t > 240 {
		t = 240
	}
	return t
}

var (
	prefixRE = regexp.MustCompile(`(?i)^\s*(?:corrected(?:\s+line)?|output|answer)\s*:\s*`)
	multiNL  = regexp.MustCompile(`\s*\n+\s*`)
)

// cleanOutput turns a chat reply into the one line it should be.
func cleanOutput(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "`\"'“”‘’")
	s = prefixRE.ReplaceAllString(s, "")
	if i := strings.Index(strings.ToLower(s), "here is the corrected line:"); i == 0 {
		s = s[len("here is the corrected line:"):]
	}
	// The request stops at a newline, but a model may still add one.
	if lines := multiNL.Split(s, -1); len(lines) > 1 {
		for _, line := range lines {
			if t := strings.TrimSpace(line); t != "" {
				s = t
				break
			}
		}
	}
	s = strings.Trim(s, "`\"'“”‘’")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return strings.TrimSpace(s)
}

var digitsRE = regexp.MustCompile(`\d+`)

// Review decides whether a correction is safe to apply. A 350M model can
// occasionally rewrite a phrase; the guardrail keeps the original when the
// edit is too large or a number changed.
func Review(original, corrected string) Result {
	res := Result{Original: original, Corrected: corrected, Verdict: Unchanged}
	a := strings.TrimSpace(original)
	b := strings.TrimSpace(corrected)
	switch {
	case b == "":
		res.Verdict, res.Reason = Rejected, "empty correction"
		return res
	case a == b:
		return res
	}
	d := ComputeDiff(a, b)
	res.Edits = d.Edits
	if len(d.Original) == 0 {
		res.Verdict = Rejected
		res.Reason = "empty original"
		return res
	}
	if ok, reason := minimalWordEdit(a, b); !ok {
		res.Verdict, res.Reason = Rejected, reason
		return res
	}
	if reason := punctuationOrCaseRegression(a, b); reason != "" {
		res.Verdict, res.Reason = Rejected, reason
		return res
	}
	if before, after := digitsRE.FindAllString(a, -1), digitsRE.FindAllString(b, -1); !sameStrings(before, after) {
		res.Verdict, res.Reason = Rejected, "numbers changed"
		return res
	}
	if !sameTimes(a, b) {
		res.Verdict, res.Reason = Rejected, "a time expression changed"
		return res
	}
	if !samePersons(a, b) {
		res.Verdict, res.Reason = Rejected, "the speaker/pronoun changed"
		return res
	}
	res.Verdict = Accepted
	return res
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// OpKind is one piece of a word diff.
type OpKind uint8

const (
	Equal OpKind = iota
	Delete
	Insert
)

// Op is a run of words.
type Op struct {
	Kind OpKind
	Text string
}

// Diff is a word-level change between two lines.
type Diff struct {
	Original  []string
	Corrected []string
	Ops       []Op
	Edits     int
	Rate      float64
}

// ComputeDiff compares two lines by words.
func ComputeDiff(a, b string) Diff {
	ta := words(a)
	tb := words(b)
	d := Diff{Original: ta, Corrected: tb}
	n, m := len(ta), len(tb)
	if n == 0 && m == 0 {
		return d
	}
	if n*m > 40000 {
		// Very long lines: compare by a simple prefix/suffix guard.
		d.Edits = max(n-m, m-n)
		if d.Edits == 0 && strings.TrimSpace(a) != strings.TrimSpace(b) {
			d.Edits = 1
		}
		d.Rate = float64(d.Edits) / float64(max(n, 1))
		d.Ops = []Op{{Kind: Delete, Text: a}, {Kind: Insert, Text: b}}
		return d
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if strings.EqualFold(ta[i], tb[j]) {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	lcs := dp[0][0]
	d.Edits = max(n, m) - lcs
	if n > 0 {
		d.Rate = float64(d.Edits) / float64(n)
	}
	var raw []Op
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case strings.EqualFold(ta[i], tb[j]):
			raw = append(raw, Op{Equal, ta[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			raw = append(raw, Op{Delete, ta[i]})
			i++
		default:
			raw = append(raw, Op{Insert, tb[j]})
			j++
		}
	}
	for ; i < n; i++ {
		raw = append(raw, Op{Delete, ta[i]})
	}
	for ; j < m; j++ {
		raw = append(raw, Op{Insert, tb[j]})
	}
	d.Ops = mergeOps(raw)
	return d
}

func words(s string) []string {
	return strings.Fields(strings.TrimSpace(s))
}

func mergeOps(in []Op) []Op {
	var out []Op
	for _, op := range in {
		if n := len(out); n > 0 && out[n-1].Kind == op.Kind {
			out[n-1].Text += " " + op.Text
			continue
		}
		out = append(out, op)
	}
	return out
}

var timeRE = regexp.MustCompile(`(?i)\b(?:\d{1,2}:\d{2}|\d{1,2}\s*(?:am|pm)|noon|midnight|o'?clock)\b`)

func sameTimes(a, b string) bool {
	times := func(s string) []string {
		out := timeRE.FindAllString(strings.ToLower(s), -1)
		for i := range out {
			out[i] = strings.ReplaceAll(out[i], "'", "")
		}
		return out
	}
	return sameStrings(times(a), times(b))
}

var personWords = map[string]int{
	"i": 0, "me": 0, "my": 0, "mine": 0, "we": 0, "us": 0, "our": 0, "ours": 0,
	"you": 1, "your": 1, "yours": 1, "you're": 1, "youre": 1,
	"he": 2, "him": 2, "his": 2, "she": 2, "her": 2, "hers": 2,
	"it": 2, "its": 2, "they": 2, "them": 2, "their": 2, "theirs": 2, "they're": 2, "theyre": 2,
}

func samePersons(a, b string) bool {
	count := func(s string) [3]int {
		var out [3]int
		for _, w := range strings.Fields(strings.ToLower(s)) {
			w = strings.Trim(w, ".,!?;:\"'()")
			if p, ok := personWords[w]; ok {
				out[p]++
			}
		}
		return out
	}
	return count(a) == count(b)
}

// minimalWordEdit enforces the core promise: a correction may fix a word in
// place, but it may not add, drop, move, or swap in a different word. Lines
// that fail here keep their original text.
func minimalWordEdit(a, b string) (bool, string) {
	ta, tb := wordForms(a), wordForms(b)
	if len(ta) != len(tb) {
		return false, "words were added or removed"
	}
	changed := 0
	for i := range ta {
		if ta[i] == tb[i] {
			continue
		}
		if !nearWord(ta[i], tb[i]) {
			return false, fmt.Sprintf("a word was replaced (%s -> %s)", ta[i], tb[i])
		}
		changed++
	}
	limit := len(ta) / 3
	if limit < 1 {
		limit = 1
	}
	if changed > limit {
		return false, "too many words were replaced"
	}
	return true, ""
}

func wordForms(s string) []string {
	f := strings.Fields(s)
	out := make([]string, len(f))
	for i, w := range f {
		out[i] = normalizeWord(w)
	}
	return out
}

func normalizeWord(w string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(w) {
		switch r {
		case '\'', '’', '‘', '`', '´':
			continue
		}
		r = unaccent(r)
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func unaccent(r rune) rune {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å':
		return 'a'
	case 'ç':
		return 'c'
	case 'è', 'é', 'ê', 'ë':
		return 'e'
	case 'ì', 'í', 'î', 'ï':
		return 'i'
	case 'ñ':
		return 'n'
	case 'ò', 'ó', 'ô', 'õ', 'ö':
		return 'o'
	case 'ù', 'ú', 'û', 'ü':
		return 'u'
	case 'ý', 'ÿ':
		return 'y'
	}
	return r
}

// nearWord reports whether b is a plausible in-place correction of a
// (spelling, accent, apostrophe, or small inflection), not a synonym.
func nearWord(a, b string) bool {
	if a == b {
		return true
	}
	if a == "" || b == "" {
		return false
	}
	ra, rb := []rune(a), []rune(b)
	if ra[0] != rb[0] {
		return false
	}
	d := runeDistance(ra, rb)
	if d == 0 {
		return true
	}
	n := len(ra)
	if len(rb) > n {
		n = len(rb)
	}
	switch {
	case n <= 3:
		return d <= 2
	case n == 4:
		return d <= 3
	case d <= 2:
		return true
	default:
		return n >= 8 && d <= 3
	}
}

func runeDistance(a, b []rune) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// punctuationOrCaseRegression rejects edits that delete a final sentence mark
// or lowercase a word. Adding punctuation or capitalization is allowed.
func punctuationOrCaseRegression(a, b string) string {
	if ta, tb := finalMark(a), finalMark(b); ta != 0 && ta != tb {
		return "the final punctuation changed"
	}
	fa, fb := strings.Fields(a), strings.Fields(b)
	if len(fa) == len(fb) {
		for i := range fa {
			ra, rb := firstLetter(fa[i]), firstLetter(fb[i])
			if unicode.IsUpper(ra) && unicode.IsLower(rb) {
				return "capitalization was removed"
			}
		}
	}
	return ""
}

func firstLetter(s string) rune {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return r
		}
	}
	return 0
}

// finalMark returns the last !, ?, or . before any closing quote or bracket.
func finalMark(s string) rune {
	s = strings.TrimSpace(s)
	for len(s) > 0 {
		r := []rune(s)
		last := r[len(r)-1]
		switch last {
		case '\'', '"', '’', '”', '‘', '“', ')', ']', '}':
			s = strings.TrimSpace(string(r[:len(r)-1]))
			continue
		}
		if last == '.' || last == '!' || last == '?' || last == '…' {
			return last
		}
		return 0
	}
	return 0
}
