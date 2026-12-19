package search

import (
	"math"
	"testing"
	"time"

	"github.com/vshulcz/deja-vu/internal/model"
)

func diversityHit(id, project string, score float64) Hit {
	return Hit{
		Session: model.Session{ID: id, Harness: "claude", Project: project, Updated: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		Score:   score,
	}
}

func TestDiversifyProjectsLetsAnotherProjectIntoTheHead(t *testing.T) {
	hits := []Hit{
		diversityHit("a1", "big", 10),
		diversityHit("a2", "big", 9.9),
		diversityHit("a3", "big", 9.8),
		diversityHit("a4", "big", 9.7),
		diversityHit("b1", "other", 8),
	}
	diversifyProjects(hits)
	if hits[0].Session.ID != "a1" {
		t.Fatalf("the top hit must keep its place, got %s", hits[0].Session.ID)
	}
	pos := 0
	for i, h := range hits {
		if h.Session.ID == "b1" {
			pos = i
		}
	}
	if pos == 0 || pos >= 4 {
		t.Fatalf("other project's best hit at %d, want it inside the head: %s %s %s %s %s",
			pos, hits[0].Session.ID, hits[1].Session.ID, hits[2].Session.ID, hits[3].Session.ID, hits[4].Session.ID)
	}
	for i := 1; i < len(hits); i++ {
		if hits[i-1].Score < hits[i].Score {
			t.Fatalf("scores are not ordered after diversification: %v then %v", hits[i-1].Score, hits[i].Score)
		}
	}
}

func TestDiversifyProjectsLeavesOneProjectAlone(t *testing.T) {
	hits := []Hit{
		diversityHit("a1", "big", 10),
		diversityHit("a2", "big", 9.9),
		diversityHit("a3", "big", 9.8),
	}
	before := append([]Hit(nil), hits...)
	diversifyProjects(hits)
	for i := range hits {
		if hits[i].Session.ID != before[i].Session.ID || hits[i].Score != before[i].Score {
			t.Fatalf("single-project ranking changed at %d: %s %v, want %s %v",
				i, hits[i].Session.ID, hits[i].Score, before[i].Session.ID, before[i].Score)
		}
	}
}

func TestDiversifyProjectsKeepsProjectOrderAndLocalImportedTogether(t *testing.T) {
	hits := []Hit{
		diversityHit("local1", "app", 10),
		diversityHit("local2", "app", 9),
		diversityHit("peer1", "imported:app", 8.9),
		diversityHit("other1", "other", 8),
		diversityHit("local3", "app", 7.9),
	}
	diversifyProjects(hits)
	appOrder := make([]string, 0, 4)
	otherPos := -1
	for i, h := range hits {
		if projectDiversityKey(h.Session) == "app" {
			appOrder = append(appOrder, h.Session.ID)
		}
		if h.Session.ID == "other1" {
			otherPos = i
		}
	}
	want := []string{"local1", "local2", "peer1", "local3"}
	for i := range want {
		if appOrder[i] != want[i] {
			t.Fatalf("same-project order = %v, want %v", appOrder, want)
		}
	}
	if otherPos == -1 || otherPos >= 4 {
		t.Fatalf("other project at %d, want it inside the head", otherPos)
	}
}

func spawnedHit(id, parent, project string, score float64) Hit {
	h := diversityHit(id, project, score)
	h.Session.Kind = model.KindSidechain
	h.Session.Parent = parent
	return h
}

func TestDiversifyProjectsDemotesSpawnedSessions(t *testing.T) {
	hits := []Hit{
		spawnedHit("s1", "main", "app", 10),
		diversityHit("main", "app", 6),
	}
	diversifyProjects(hits)
	if hits[0].Session.ID != "main" {
		t.Fatalf("spawned hit stayed first: %s %v, %s %v",
			hits[0].Session.ID, hits[0].Score, hits[1].Session.ID, hits[1].Score)
	}
	if got := hits[1].Score; math.Abs(got-10*spawnedScorePenalty*projectDiversityDecay) > 1e-9 {
		t.Fatalf("spawned hit score = %v, want base * penalty * project decay", got)
	}
}

func TestDiversifyProjectsSinksSiblingsBehindOtherSubagents(t *testing.T) {
	hits := []Hit{
		spawnedHit("a1", "parent-a", "app-a", 10),
		spawnedHit("a2", "parent-a", "app-a", 10),
		spawnedHit("b1", "parent-b", "app-b", 8),
	}
	diversifyProjects(hits)
	order := make([]string, len(hits))
	for i, h := range hits {
		order[i] = h.Session.ID
	}
	if order[0] != "a1" || order[1] != "b1" || order[2] != "a2" {
		t.Fatalf("sibling decay order = %v, want [a1 b1 a2]", order)
	}
}
