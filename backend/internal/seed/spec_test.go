package seed

import (
	"encoding/json"
	"testing"
)

func TestDemoSeedSpecIsStructurallyValid(t *testing.T) {
	if err := ValidateSpecIDs(); err != nil {
		t.Fatalf("ValidateSpecIDs() error = %v", err)
	}
	if len(demoPhases) != 4 {
		t.Fatalf("phase count = %d, want 4", len(demoPhases))
	}
	if len(demoCharacters) != 2 {
		t.Fatalf("character count = %d, want 2", len(demoCharacters))
	}
	if len(demoClues) != 2 {
		t.Fatalf("clue count = %d, want 2", len(demoClues))
	}
	if len(demoSearchPoints) != 2 {
		t.Fatalf("search point count = %d, want 2", len(demoSearchPoints))
	}

	seenPhases := map[string]struct{}{}
	for _, phase := range demoPhases {
		if _, exists := seenPhases[phase.Key]; exists {
			t.Fatalf("duplicate phase key %q", phase.Key)
		}
		seenPhases[phase.Key] = struct{}{}
		if len(phase.AllowedActions) == 0 {
			t.Fatalf("phase %q has no allowed actions", phase.Key)
		}
	}

	var policy struct {
		Murder struct {
			DefaultSearchQuota int      `json:"default_search_quota"`
			CulpritKeys        []string `json:"culprit_character_keys"`
			VotingKeys         []string `json:"voting_character_keys"`
		} `json:"murder"`
	}
	if err := json.Unmarshal(murderPolicy(), &policy); err != nil {
		t.Fatalf("decode murder policy: %v", err)
	}
	if policy.Murder.DefaultSearchQuota != 1 {
		t.Fatalf("default search quota = %d", policy.Murder.DefaultSearchQuota)
	}
	if len(policy.Murder.CulpritKeys) != 1 || policy.Murder.CulpritKeys[0] != "killer" {
		t.Fatalf("culprit keys = %#v", policy.Murder.CulpritKeys)
	}
	if len(policy.Murder.VotingKeys) != 2 {
		t.Fatalf("voting keys = %#v", policy.Murder.VotingKeys)
	}
}

func TestDemoSearchPointsExposeIndependentClues(t *testing.T) {
	clues := map[string]struct{}{}
	for _, clue := range demoClues {
		clues[clue.ID] = struct{}{}
	}
	seenPoints := map[string]struct{}{}
	for _, point := range demoSearchPoints {
		if _, exists := seenPoints[point.Key]; exists {
			t.Fatalf("duplicate search point key %q", point.Key)
		}
		seenPoints[point.Key] = struct{}{}
		if _, exists := clues[point.ClueID]; !exists {
			t.Fatalf("search point %q references unknown clue %q", point.Key, point.ClueID)
		}
	}
	usedClues := map[string]int{}
	for _, point := range demoSearchPoints {
		usedClues[point.ClueID]++
	}
	for clueID, count := range usedClues {
		if count != 1 {
			t.Fatalf("clue %q mapped by %d search points, want 1", clueID, count)
		}
	}
}
