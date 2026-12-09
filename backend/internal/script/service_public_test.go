package script

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/apperror"
)

func publicContentFixture() Content {
	privateProfile := "private-profile"
	privatePayload := "private-payload"
	privateText := "private-text"
	revealGate := "reveal-gate"
	return Content{
		Script: Script{
			ID:      "script-id",
			Title:   "公开剧本",
			Summary: stringPointer("一个公开可玩的推理案件。"),
			Status:  "published",
		},
		Version: Version{
			ID:                 "version-id",
			ScriptID:           "script-id",
			VersionNo:          3,
			VersionKind:        "release",
			Status:             "published_public",
			SchemaVersion:      "1.0.0",
			Blueprint:          json.RawMessage(`{"secret":"blueprint"}`),
			PackageURI:         stringPointer("s3://package"),
			Manifest:           json.RawMessage(`{"secret":"manifest"}`),
			ValidationReport:   json.RawMessage(`{"secret":"report"}`),
			ValidationStatus:   "passed",
			BlockingIssueCount: 0,
			CreatedAt:          time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
			RowVersion:         7,
		},
		Characters: []Character{
			{
				ID:                "character-public",
				CharacterKey:      "detective",
				DisplayName:       "林岚",
				RoleClass:         "player_role",
				PublicProfile:     "公开档案",
				PublicGoals:       []string{"找出真相"},
				Attributes:        json.RawMessage(`{"secret":"attribute"}`),
				PrivateProfileRef: &privateProfile,
				PrivatePayloadID:  &privatePayload,
				Visibility:        "role",
				Sensitivity:       "D2",
				SourceRefs:        json.RawMessage(`[]`),
				SortOrder:         1,
			},
			{
				ID:          "character-runtime",
				DisplayName: "运行时角色",
				Visibility:  "runtime",
			},
		},
		Clues: []Clue{
			{
				ID:               "clue-hidden",
				Title:            "隐藏线索",
				PublicText:       stringPointer("公开线索文本"),
				PrivateTextRef:   &privateText,
				PrivatePayloadID: &privatePayload,
				Visibility:       "player",
				Sensitivity:      "D2",
				RevealGateID:     &revealGate,
			},
		},
		Endings: []Ending{{Title: "隐藏结局", IsHidden: true}},
		Assets:  []Asset{{ID: "asset-private", Visibility: "private"}},
		SearchPoints: []SearchPoint{
			{
				ID:                "search-point-room",
				PointKey:          "drawer",
				StageID:           "stage-id",
				Title:             "船长室抽屉",
				PublicDescription: "抽屉残留票根。",
				MaxSearches:       1,
				ConflictPolicy:    "first_wins",
				Visibility:        "room",
				RevealGateID:      &revealGate,
				Metadata:          json.RawMessage(`{"secret":"metadata"}`),
			},
			{
				ID:          "search-point-player",
				Title:       "玩家专属",
				Visibility:  "player",
				MaxSearches: 1,
			},
		},
		PointClues: []SearchPointClue{{SearchPointID: "search-point-room", ClueID: "clue-hidden"}},
	}
}

func TestPublicDetailProjectionFiltersPrivateAndInternalData(t *testing.T) {
	detail := PublicScriptDetail{
		Script:  publicScript(publicContentFixture().Script),
		Version: publicVersionSummary(publicContentFixture().Version),
		Content: publicContent(publicContentFixture()),
	}

	raw, err := json.Marshal(detail)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	for _, forbidden := range []string{
		"owner_user_id",
		"active_draft_version_id",
		"published_version_id",
		"blueprint",
		"package_uri",
		"manifest",
		"validation_report",
		"private_profile_ref",
		"private_text_ref",
	} {
		if containsJSONKey(payload, forbidden) {
			t.Fatalf("public detail leaked %q: %s", forbidden, string(raw))
		}
	}

	if detail.Script.Title != "公开剧本" || detail.Version.VersionNo != 3 {
		t.Fatalf("public metadata = %#v / %#v", detail.Script, detail.Version)
	}
	if len(detail.Content.Characters) != 1 {
		t.Fatalf("characters = %#v", detail.Content.Characters)
	}
	character := detail.Content.Characters[0]
	if character.DisplayName != "林岚" ||
		character.PublicProfile != "公开档案" ||
		len(character.PublicGoals) != 1 {
		t.Fatalf("public character = %#v", character)
	}
	if len(detail.Content.SearchPoints) != 1 {
		t.Fatalf("search points = %#v", detail.Content.SearchPoints)
	}
	searchPoint := detail.Content.SearchPoints[0]
	if searchPoint.Title != "船长室抽屉" ||
		searchPoint.PublicDescription != "抽屉残留票根。" ||
		searchPoint.MaxSearches != 1 {
		t.Fatalf("public search point = %#v", searchPoint)
	}
}

func TestPublicDetailRejectsInvalidScriptID(t *testing.T) {
	service := NewService(nil)
	_, err := service.PublicDetail(context.Background(), "not-a-ulid")
	if !hasAppErrorCode(err, "CONTENT_NOT_FOUND") {
		t.Fatalf("PublicDetail(invalid) error = %v", err)
	}
}

func containsJSONKey(payload map[string]any, key string) bool {
	if _, ok := payload[key]; ok {
		return true
	}
	for _, value := range payload {
		switch typed := value.(type) {
		case map[string]any:
			if containsJSONKey(typed, key) {
				return true
			}
		case []any:
			for _, item := range typed {
				if object, ok := item.(map[string]any); ok && containsJSONKey(object, key) {
					return true
				}
			}
		}
	}
	return false
}

func hasAppErrorCode(err error, code string) bool {
	var appErr apperror.Error
	return errors.As(err, &appErr) && appErr.Code == code
}
