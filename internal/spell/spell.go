// Package spell finds high-confidence spelling corrections in a transcript
// line using compact word lists. It only changes a lowercase word when
// exactly one common dictionary word is one insertion or one vowel swap
// away, so names, slang, loanwords, and ambiguous words stay untouched.
package spell

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"sort"
	"strings"
	"sync"
	"unicode"
)

//go:embed dict/it_known.txt.gz
var italianKnown []byte

//go:embed dict/it_suggest.txt.gz
var italianSuggest []byte

//go:embed dict/en.txt.gz
var english []byte

type group struct {
	prefix [2]rune
	length int
}

type dictionary struct {
	known  []string
	groups map[group][]string
}

var (
	mu    sync.Mutex
	cache = map[string]*dictionary{}
)

func lists(lang string) (known, suggest []byte) {
	switch lang {
	case "it":
		return italianKnown, italianSuggest
	case "en":
		return english, english
	}
	return nil, nil
}

func load(lang string) *dictionary {
	known, suggest := lists(lang)
	if known == nil {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	if d := cache[lang]; d != nil {
		return d
	}
	d := &dictionary{
		known:  make([]string, 0, 400000),
		groups: make(map[group][]string, 400000),
	}
	scan(known, func(word string) {
		if key := normalize(word); key != "" {
			d.known = append(d.known, key)
		}
	})
	sort.Strings(d.known)
	scan(suggest, func(word string) {
		key := normalize(word)
		if key == "" {
			return
		}
		g := groupOf(key)
		d.groups[g] = append(d.groups[g], strings.ToLower(word))
	})
	cache[lang] = d
	return d
}

func scan(data []byte, fn func(string)) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return
	}
	defer zr.Close()
	sc := bufio.NewScanner(zr)
	for sc.Scan() {
		if word := strings.TrimSpace(sc.Text()); word != "" {
			fn(word)
		}
	}
}

// Fix returns text with confident lowercase spelling fixes applied and the
// number of words changed. lang is an ISO code such as "it" or "en".
func Fix(text, lang string) (string, int) {
	d := load(lang)
	if d == nil || strings.TrimSpace(text) == "" {
		return text, 0
	}
	tokens := strings.Fields(text)
	changed := 0
	for i, token := range tokens {
		lead, core, trail := affixes(token)
		if core == "" || len([]rune(core)) < 5 || !lowercaseWord(core) {
			continue
		}
		if strings.ContainsAny(core, "'’") {
			continue
		}
		key := normalize(core)
		if key == "" || d.has(key) || hasDigit(key) {
			continue
		}
		word, ok := d.uniqueNeighbour(key)
		if !ok {
			continue
		}
		tokens[i] = lead + word + trail
		changed++
	}
	if changed == 0 {
		return text, 0
	}
	return strings.Join(tokens, " "), changed
}

func (d *dictionary) has(key string) bool {
	i := sort.SearchStrings(d.known, key)
	return i < len(d.known) && d.known[i] == key
}

func (d *dictionary) uniqueNeighbour(key string) (string, bool) {
	r := []rune(key)
	if len(r) < 2 {
		return "", false
	}
	var found string
	count, bestKind := 0, 0
	for _, n := range []int{len(r), len(r) + 1} {
		g := group{prefix: [2]rune{r[0], r[1]}, length: n}
		for _, word := range d.groups[g] {
			candidate := normalize(word)
			if candidate == key {
				continue
			}
			kind := confidentEdit(key, candidate)
			if kind == 0 {
				continue
			}
			switch {
			case kind > bestKind:
				bestKind, found, count = kind, word, 1
			case kind == bestKind && normalize(found) != candidate:
				count++
			}
		}
	}
	if count != 1 {
		return "", false
	}
	return found, true
}

func groupOf(key string) group {
	r := []rune(key)
	var p [2]rune
	copy(p[:], r)
	return group{prefix: p, length: len(r)}
}

func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch r {
		case '\'', '’':
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func affixes(token string) (string, string, string) {
	r := []rune(token)
	start, end := 0, len(r)
	for start < end && !unicode.IsLetter(r[start]) && !unicode.IsDigit(r[start]) {
		start++
	}
	for end > start && !unicode.IsLetter(r[end-1]) && !unicode.IsDigit(r[end-1]) {
		end--
	}
	return string(r[:start]), string(r[start:end]), string(r[end:])
}

func lowercaseWord(s string) bool {
	seen := false
	for _, r := range s {
		if !unicode.IsLetter(r) {
			continue
		}
		if unicode.IsUpper(r) {
			return false
		}
		seen = true
	}
	return seen
}

func hasDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// confidentEdit accepts only a one-letter insertion or a single vowel
// substitution. Deletions and consonant swaps are too easy to confuse with
// names, slang, and loanwords.
func confidentEdit(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	switch {
	case len(rb) == len(ra)+1:
		i := 0
		for i < len(ra) && ra[i] == rb[i] {
			i++
		}
		if string(ra[i:]) == string(rb[i+1:]) {
			return 2
		}
	case len(ra) == len(rb):
		mismatch, at := 0, 0
		var x, y rune
		for i := range ra {
			if ra[i] != rb[i] {
				mismatch++
				at, x, y = i, ra[i], rb[i]
				if mismatch > 1 {
					return 0
				}
			}
		}
		// A final-vowel swap is usually a different inflection, not a typo.
		if mismatch == 1 && at < len(ra)-1 && isVowel(x) && isVowel(y) {
			return 1
		}
	}
	return 0
}

func isVowel(r rune) bool {
	switch r {
	case 'a', 'e', 'i', 'o', 'u', 'à', 'á', 'è', 'é', 'ì', 'í', 'ò', 'ó', 'ù', 'ú':
		return true
	}
	return false
}
