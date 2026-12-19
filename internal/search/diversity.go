package search

import (
	"math"
	"sort"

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

// diversifyProjects re-ranks hits so a single project cannot monopolise the
// head of the list. The highest-ranked hit of each project keeps its score;
// the nth further hit from the same project is weighted by decay^(n-1). Hits
// from a project that matches alone are left untouched, unless a spawned
// session is among them.
func diversifyProjects(hits []Hit) {
	if len(hits) < 2 {
		return
	}
	distinct := make(map[string]struct{}, 4)
	spawned := false
	for i := range hits {
		distinct[projectDiversityKey(hits[i].Session)] = struct{}{}
		if hits[i].Session.IsSpawned() {
			hits[i].Score *= spawnedScorePenalty
			spawned = true
		}
	}
	if len(distinct) < 2 && !spawned {
		return
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	seen := make(map[string]int, len(distinct))
	seenSpawned := make(map[string]int)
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
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	liftNotesAboveTheirSource(hits)
}

// projectDiversityKey groups the local and imported copies of a project
// together, so sync does not hand one project two shares of the page.
func projectDiversityKey(s model.Session) string {
	if key := s.BareProject(); key != "" {
		return key
	}
	return s.Project
}
