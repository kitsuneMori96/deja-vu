package search

import (
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/vshulcz/deja-vu/internal/cjkfold"
	"github.com/vshulcz/deja-vu/internal/model"
)

// projectDiversityDecay is how much each further hit from a project that is
// already represented at the top of the ranking costs. Without it one project
// with many similar sessions could fill the whole page: a query shared by a
// large project and a small one was answered by the large project alone, and
// the other project's best session sat far below the page. Applying a mild
// geometric decay keeps the strongest hits first while letting the best of
// every other project surface within reach.
const projectDiversityDecay = 0.9

// Spawned sessions are working notes of another session, not the reader's
// conversation, so they start behind a main session and sink faster when
// several share a parent.
const (
	spawnedScorePenalty   = 0.25
	spawnedDiversityDecay = 0.5
)

// Repeated matched passages — a batch of sessions launched with the same
// template prompt, for instance — crowd the page just as one busy project
// does, and a project-share decay barely moves them when they were the whole
// head of the list. Each further hit quoting the same passage around the query
// is weighted by contentDiversityDecay^(n-1).
const (
	contentDiversityDecay    = 0.5
	contentDiversityMinRunes = 24
	contentWindowBefore      = 100
	contentWindowAfter       = 200
)

// diversifyProjects re-ranks hits so a single project cannot monopolise the
// head of the list. The highest-ranked hit of each project keeps its score;
// the nth further hit from the same project is weighted by decay^(n-1). Hits
// from a project that matches alone are left untouched, unless a spawned
// session or repeated matched passage is among them.
func diversifyProjects(hits []Hit) {
	if len(hits) < 2 {
		return
	}
	distinct := make(map[string]struct{}, 4)
	contentSeen := make(map[string]int, 4)
	spawned := false
	repeatedContent := false
	for i := range hits {
		distinct[projectDiversityKey(hits[i].Session)] = struct{}{}
		if hits[i].Session.IsSpawned() {
			hits[i].Score *= spawnedScorePenalty
			spawned = true
		}
		if key := hitContentKey(hits[i]); key != "" {
			contentSeen[key]++
			if contentSeen[key] > 1 {
				repeatedContent = true
			}
		}
	}
	if len(distinct) < 2 && !spawned && !repeatedContent {
		return
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	seen := make(map[string]int, len(distinct))
	seenSpawned := make(map[string]int)
	seenContent := make(map[string]int, len(contentSeen))
	for i := range hits {
		s := hits[i].Session
		key := projectDiversityKey(s)
		n := seen[key]
		seen[key] = n + 1
		if n > 0 {
			hits[i].Score *= math.Pow(projectDiversityDecay, float64(n))
		}
		if s.IsSpawned() {
			parent := s.ParentKey()
			if parent == "" {
				parent = s.Key()
			}
			m := seenSpawned[parent]
			seenSpawned[parent] = m + 1
			if m > 0 {
				hits[i].Score *= math.Pow(spawnedDiversityDecay, float64(m))
			}
		}
		if contentKey := hitContentKey(hits[i]); contentKey != "" {
			m := seenContent[contentKey]
			seenContent[contentKey] = m + 1
			if m > 0 {
				hits[i].Score *= math.Pow(contentDiversityDecay, float64(m))
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	liftNotesAboveTheirSource(hits)
}

// contentMatchKey fingerprints the window of the first matched passage around
// the query. The whole message often differs only in a file path or an id at
// the far end, while what the reader is shown — and what matched — is the same
// text across a batch.
func contentMatchKey(texts, tokens, foldedTokens []string) string {
	var text string
	for _, t := range texts {
		if strings.TrimSpace(t) != "" {
			text = t
			break
		}
	}
	if text == "" {
		return ""
	}
	low := lower(text)
	start, end, ok := contentWindow(low, tokens)
	if !ok && len(foldedTokens) > 0 {
		folded := cjkfold.String(cjkfold.WidthString(low))
		if fs, fe, fok := contentWindow(folded, foldedTokens); fok {
			low, start, end, ok = folded, fs, fe, true
		}
	}
	if !ok {
		return ""
	}
	window := strings.Join(strings.Fields(low[start:end]), " ")
	if utf8.RuneCountInString(window) < contentDiversityMinRunes {
		return ""
	}
	return window
}

func contentWindow(low string, tokens []string) (start, end int, ok bool) {
	at := -1
	for _, tok := range tokens {
		if tok == "" {
			continue
		}
		if p := strings.Index(low, tok); p >= 0 && (at < 0 || p < at) {
			at = p
		}
	}
	if at < 0 {
		return 0, 0, false
	}
	start = at
	for n := 0; n < contentWindowBefore && start > 0; n++ {
		_, size := utf8.DecodeLastRuneInString(low[:start])
		start -= size
	}
	end = at
	for n := 0; n < contentWindowAfter && end < len(low); n++ {
		_, size := utf8.DecodeRuneInString(low[end:])
		end += size
	}
	return start, end, true
}

func hitContentKey(h Hit) string {
	if h.matchKey != "" {
		return h.matchKey
	}
	if len(h.Snippets) == 0 {
		return ""
	}
	key := strings.Join(strings.Fields(lower(h.Snippets[0])), " ")
	if utf8.RuneCountInString(key) < contentDiversityMinRunes {
		return ""
	}
	return key
}

// projectDiversityKey groups the local and imported copies of a project
// together, so sync does not hand one project two shares of the page.
func projectDiversityKey(s model.Session) string {
	if key := s.BareProject(); key != "" {
		return key
	}
	return s.Project
}
