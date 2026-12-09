package seed

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mysteryverse/mysteryverse/backend/internal/platform/database"
	"github.com/mysteryverse/mysteryverse/backend/internal/platform/id"
)

type Result struct {
	OwnerUserID     string
	RuleTemplateID  string
	ScriptID        string
	ScriptVersionID string
	PublicSlug      string
	AlreadyPresent  bool
}

type Seeder struct {
	db *database.DB
}

func New(db *database.DB) *Seeder {
	return &Seeder{db: db}
}

func (s *Seeder) Run(ctx context.Context) (Result, error) {
	if s.db == nil || s.db.SQL() == nil {
		return Result{}, fmt.Errorf("seed database is not configured")
	}
	conn, err := s.db.SQL().Conn(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("acquire seed database connection: %w", err)
	}
	defer func() {
		_ = conn.Close()
	}()

	var acquired int
	if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 30)", DemoLockName).Scan(&acquired); err != nil {
		return Result{}, fmt.Errorf("acquire demo seed lock: %w", err)
	}
	if acquired != 1 {
		return Result{}, fmt.Errorf("demo seed lock was not acquired")
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releaseCtx, "SELECT RELEASE_LOCK(?)", DemoLockName)
	}()

	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Result{}, fmt.Errorf("begin demo seed transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	result, err := s.seedTx(ctx, tx)
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(); err != nil {
		return Result{}, fmt.Errorf("commit demo seed: %w", err)
	}
	return result, nil
}

func (s *Seeder) seedTx(ctx context.Context, tx *sql.Tx) (Result, error) {
	exists, err := demoScriptExists(ctx, tx)
	if err != nil {
		return Result{}, err
	}
	if exists {
		if err := validateExistingDemo(ctx, tx); err != nil {
			return Result{}, err
		}
		return Result{
			OwnerUserID:     DemoOwnerUserID,
			RuleTemplateID:  DemoRuleTemplateID,
			ScriptID:        DemoScriptID,
			ScriptVersionID: DemoScriptVersionID,
			PublicSlug:      DemoPublicSlug,
			AlreadyPresent:  true,
		}, nil
	}

	if err := ensureSeedOwner(ctx, tx); err != nil {
		return Result{}, err
	}
	if err := ensureRuleTemplate(ctx, tx); err != nil {
		return Result{}, err
	}
	if err := insertScript(ctx, tx); err != nil {
		return Result{}, err
	}
	if err := insertScriptContent(ctx, tx); err != nil {
		return Result{}, err
	}

	return Result{
		OwnerUserID:     DemoOwnerUserID,
		RuleTemplateID:  DemoRuleTemplateID,
		ScriptID:        DemoScriptID,
		ScriptVersionID: DemoScriptVersionID,
		PublicSlug:      DemoPublicSlug,
		AlreadyPresent:  false,
	}, nil
}

func demoScriptExists(ctx context.Context, tx *sql.Tx) (bool, error) {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, public_slug, source_kind, status, published_version_id
		 FROM scripts
		 WHERE id = ? OR public_slug = ?`,
		DemoScriptID,
		DemoPublicSlug,
	)
	if err != nil {
		return false, fmt.Errorf("query existing demo script: %w", err)
	}
	defer rows.Close()

	count := 0
	for rows.Next() {
		var scriptID string
		var publicSlug sql.NullString
		var sourceKind string
		var status string
		var publishedVersionID sql.NullString
		if err := rows.Scan(
			&scriptID,
			&publicSlug,
			&sourceKind,
			&status,
			&publishedVersionID,
		); err != nil {
			return false, fmt.Errorf("scan existing demo script: %w", err)
		}
		count++
		if scriptID != DemoScriptID ||
			!publicSlug.Valid || publicSlug.String != DemoPublicSlug ||
			sourceKind != DemoSourceKind ||
			status != "published" ||
			!publishedVersionID.Valid ||
			publishedVersionID.String != DemoScriptVersionID {
			return false, fmt.Errorf(
				"demo seed identity conflict: fixed ID or public slug is owned by incompatible data",
			)
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("iterate existing demo script: %w", err)
	}
	if count > 1 {
		return false, fmt.Errorf("demo seed identity conflict: duplicate fixed ID/public slug records")
	}
	return count == 1, nil
}

func ensureSeedOwner(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, public_no, status FROM users WHERE id = ? OR public_no = ?`,
		DemoOwnerUserID,
		DemoOwnerPublicNo,
	)
	if err != nil {
		return fmt.Errorf("query demo seed owner: %w", err)
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		var userID string
		var publicNo string
		var status string
		if err := rows.Scan(&userID, &publicNo, &status); err != nil {
			return fmt.Errorf("scan demo seed owner: %w", err)
		}
		if userID != DemoOwnerUserID || publicNo != DemoOwnerPublicNo || status != "active" {
			return fmt.Errorf("demo seed owner identity conflict")
		}
		found = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate demo seed owner: %w", err)
	}
	if !found {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO users (
				id, public_no, status, risk_level, terms_version, privacy_version
			) VALUES (?, ?, 'active', 0, '2026-11', '2026-11')`,
			DemoOwnerUserID,
			DemoOwnerPublicNo,
		); err != nil {
			return fmt.Errorf("insert demo seed owner: %w", err)
		}
	}

	var profileID string
	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM user_profiles WHERE user_id = ?`,
		DemoOwnerUserID,
	).Scan(&profileID)
	if err == nil {
		if profileID != DemoOwnerProfileID {
			return fmt.Errorf("demo seed owner profile identity conflict")
		}
		return nil
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("query demo seed owner profile: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO user_profiles (
			id, user_id, nickname, avatar_uri, bio, locale, timezone,
			preferences_json, privacy_json, moderation_status, row_version
		) VALUES (?, ?, 'MysteryVerse 官方', NULL, '系统 DEMO 内容维护账号',
			'zh-CN', 'Asia/Shanghai', ?, ?, 'approved', 1)`,
		DemoOwnerProfileID,
		DemoOwnerUserID,
		jsonValue(map[string]any{"schema_version": "1.0.0"}),
		jsonValue(map[string]any{
			"history_visibility":    "private",
			"online_visibility":     "private",
			"profile_visibility":    "public",
			"friend_request_policy": "nobody",
		}),
	); err != nil {
		return fmt.Errorf("insert demo seed owner profile: %w", err)
	}
	return nil
}

func ensureRuleTemplate(ctx context.Context, tx *sql.Tx) error {
	policy := murderPolicy()
	hash := sha256.Sum256(policy)
	rows, err := tx.QueryContext(
		ctx,
		`SELECT id, game_type, status, template_key, version_no, content_hash
		 FROM rule_templates
		 WHERE id = ? OR template_key = ?`,
		DemoRuleTemplateID,
		DemoTemplateKey,
	)
	if err != nil {
		return fmt.Errorf("query demo rule template: %w", err)
	}
	defer rows.Close()

	found := false
	for rows.Next() {
		var ruleID string
		var gameType string
		var status string
		var templateKey string
		var versionNo int
		var contentHash []byte
		if err := rows.Scan(&ruleID, &gameType, &status, &templateKey, &versionNo, &contentHash); err != nil {
			return fmt.Errorf("scan demo rule template: %w", err)
		}
		if ruleID != DemoRuleTemplateID ||
			gameType != "script_murder" ||
			status != "active" ||
			templateKey != DemoTemplateKey ||
			versionNo != 1 ||
			!sameBytes(contentHash, hash[:]) {
			return fmt.Errorf("demo rule template identity or content conflict")
		}
		found = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate demo rule template: %w", err)
	}
	if found {
		return nil
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO rule_templates (
			id, template_key, version_no, game_type, name, status, schema_version,
			engine_version, config_json, owner_user_id, content_hash, published_at
		) VALUES (?, ?, 1, 'script_murder', '系统 Demo 剧本杀规则 v1', 'active',
			'1.0.0', 'murder-engine-1.0.0', ?, ?, ?, UTC_TIMESTAMP(3))`,
		DemoRuleTemplateID,
		DemoTemplateKey,
		policy,
		DemoOwnerUserID,
		hash[:],
	); err != nil {
		return fmt.Errorf("insert demo rule template: %w", err)
	}
	return nil
}

func insertScript(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO scripts (
			id, owner_user_id, public_slug, title, summary, game_type, source_kind,
			rights_type, status, cover_asset_uri, language, content_rating,
			min_players, max_players, duration_minutes, difficulty,
			ai_assisted_ratio_bp, active_draft_version_id, published_version_id
		) VALUES (?, ?, ?, '雾港最后一班船', ?,
			'script_murder', ?, 'original', 'published', NULL, 'zh-CN', '12+',
			2, 2, 90, 'standard', 0, NULL, NULL)`,
		DemoScriptID,
		DemoOwnerUserID,
		DemoPublicSlug,
		"两名玩家在雾港货站调查一张被撕毁的船票。无需 AI DM，使用确定性规则完成阅读、搜证、投票与结算。",
		DemoSourceKind,
	); err != nil {
		return fmt.Errorf("insert demo script: %w", err)
	}
	return nil
}

func insertScriptContent(ctx context.Context, tx *sql.Tx) error {
	packageHash := sha256.Sum256([]byte(DemoSeedVersion + "|" + DemoScriptVersionID))
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO script_versions (
			id, script_id, version_no, version_kind, status, schema_version,
			workflow_version, rule_template_id, blueprint_json, package_uri,
			package_hash, manifest_json, validation_status, blocking_issue_count,
			created_by, frozen_at, published_at, validation_report_json
		) VALUES (?, ?, 1, 'release', 'published_public', '1.0.0', 'system-seed-v1',
			?, ?, ?, ?, ?, 'passed', 0, ?, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3), ?)`,
		DemoScriptVersionID,
		DemoScriptID,
		DemoRuleTemplateID,
		jsonValue(map[string]any{"schema_version": "1.0.0"}),
		"script-version://"+DemoScriptVersionID,
		packageHash[:],
		jsonValue(map[string]any{
			"seed_id":      DemoPublicSlug,
			"seed_version": DemoSeedVersion,
		}),
		DemoOwnerUserID,
		jsonValue(map[string]any{
			"status":       "passed",
			"source_kind":  DemoSourceKind,
			"seed_version": DemoSeedVersion,
		}),
	); err != nil {
		return fmt.Errorf("insert demo script version: %w", err)
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO script_chapters (
			id, script_version_id, chapter_key, title, summary, sequence_no,
			source_refs_json, row_version
		) VALUES (?, ?, 'dock_case', '雾港码头', '案件发生的封闭货站。', 1, ?, 1)`,
		DemoChapterID,
		DemoScriptVersionID,
		jsonValue(map[string]any{"seed_version": DemoSeedVersion}),
	); err != nil {
		return fmt.Errorf("insert demo chapter: %w", err)
	}

	for _, phase := range demoPhases {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO script_phases (
				id, script_version_id, phase_key, phase_type, sequence_no, title,
				entry_condition_json, exit_condition_json, timeout_seconds,
				fallback_action, allowed_actions_json, visibility_scope,
				is_terminal, chapter_id, row_version
			) VALUES (?, ?, ?, ?, ?, ?, NULL, NULL, 900, ?, ?, 'room', 0, ?, 1)`,
			phase.ID,
			DemoScriptVersionID,
			phase.Key,
			phase.Type,
			phase.Sequence,
			phase.Title,
			phase.FallbackAction,
			jsonValue(phase.AllowedActions),
			DemoChapterID,
		); err != nil {
			return fmt.Errorf("insert demo phase %q: %w", phase.Key, err)
		}
	}

	for _, character := range demoCharacters {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO script_characters (
				id, script_version_id, character_key, display_name, role_class,
				public_profile, public_goals_json, attributes_json,
				private_payload_id, visibility_scope, sensitivity, source_refs_json,
				generated_origin, sort_order, row_version
			) VALUES (?, ?, ?, ?, 'player_role', ?, ?, ?, NULL, 'role', 2, ?, 'source', ?, 1)`,
			character.ID,
			DemoScriptVersionID,
			character.Key,
			character.DisplayName,
			character.Public,
			jsonValue(character.Goals),
			jsonValue(map[string]any{"seat_role": character.Key}),
			jsonValue(map[string]any{"seed_version": DemoSeedVersion}),
			character.SortOrder,
		); err != nil {
			return fmt.Errorf("insert demo character %q: %w", character.Key, err)
		}
	}

	for _, clue := range demoClues {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO script_clues (
				id, script_version_id, clue_key, title, public_text, clue_type,
				is_repeatable, max_discoveries, visibility_scope, sensitivity,
				reveal_gate_id, private_payload_id, related_fact_ids_json,
				source_refs_json, sort_order, row_version
			) VALUES (?, ?, ?, ?, ?, 'private', 0, 1, 'player', 2, NULL, NULL, ?, ?, ?, 1)`,
			clue.ID,
			DemoScriptVersionID,
			clue.Key,
			clue.Title,
			clue.PublicText,
			jsonValue(clue.RelatedFacts),
			jsonValue(map[string]any{"seed_version": DemoSeedVersion}),
			clue.SortOrder,
		); err != nil {
			return fmt.Errorf("insert demo clue %q: %w", clue.Key, err)
		}
	}

	for _, point := range demoSearchPoints {
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO script_search_points (
				id, script_version_id, point_key, phase_id, scene_id, title,
				public_description, max_searches, conflict_policy, visibility_scope,
				reveal_gate_id, metadata_json, row_version
			) VALUES (?, ?, ?, ?, NULL, ?, ?, 1, 'first_wins',
				'room', NULL, ?, 1)`,
			point.ID,
			DemoScriptVersionID,
			point.Key,
			DemoSearchPhaseID,
			point.Title,
			point.Description,
			jsonValue(map[string]any{"seed_version": DemoSeedVersion}),
		); err != nil {
			return fmt.Errorf("insert demo search point %q: %w", point.Key, err)
		}

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO script_search_point_clues (
				script_version_id, search_point_id, clue_id, weight, is_default, metadata_json
			) VALUES (?, ?, ?, 1, 1, ?)`,
			DemoScriptVersionID,
			point.ID,
			point.ClueID,
			jsonValue(map[string]any{"seed_version": DemoSeedVersion}),
		); err != nil {
			return fmt.Errorf("insert demo search point clue %q: %w", point.Key, err)
		}
	}

	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO script_publications (
			id, script_id, script_version_id, channel, status,
			active_publication_key, submitted_by, published_at, row_version
		) VALUES (?, ?, ?, 'public', 'active', ?, ?, UTC_TIMESTAMP(3), 1)`,
		DemoPublicationID,
		DemoScriptID,
		DemoScriptVersionID,
		DemoPublication,
		DemoOwnerUserID,
	); err != nil {
		return fmt.Errorf("insert demo publication: %w", err)
	}

	updateResult, err := tx.ExecContext(
		ctx,
		`UPDATE scripts
		 SET published_version_id = ?, row_version = row_version + 1
		 WHERE id = ? AND source_kind = ? AND published_version_id IS NULL`,
		DemoScriptVersionID,
		DemoScriptID,
		DemoSourceKind,
	)
	if err != nil {
		return fmt.Errorf("activate demo script version: %w", err)
	}
	affected, err := updateResult.RowsAffected()
	if err != nil {
		return fmt.Errorf("read demo script activation rows: %w", err)
	}
	if affected != 1 {
		return fmt.Errorf("activate demo script version affected %d rows, want 1", affected)
	}
	return nil
}

func validateExistingDemo(ctx context.Context, tx *sql.Tx) error {
	if err := ensureSeedOwner(ctx, tx); err != nil {
		return err
	}
	if err := ensureRuleTemplate(ctx, tx); err != nil {
		return err
	}

	var versionStatus string
	var validationStatus string
	var validationBlockingCount int
	var ruleTemplateID sql.NullString
	var frozenAt sql.NullTime
	if err := tx.QueryRowContext(
		ctx,
		`SELECT status, validation_status, blocking_issue_count, rule_template_id, frozen_at
		 FROM script_versions
		 WHERE id = ? AND script_id = ?`,
		DemoScriptVersionID,
		DemoScriptID,
	).Scan(
		&versionStatus,
		&validationStatus,
		&validationBlockingCount,
		&ruleTemplateID,
		&frozenAt,
	); err != nil {
		return fmt.Errorf("demo seed script version is incomplete: %w", err)
	}
	if versionStatus != "published_public" ||
		validationStatus != "passed" ||
		validationBlockingCount != 0 ||
		!ruleTemplateID.Valid ||
		ruleTemplateID.String != DemoRuleTemplateID ||
		!frozenAt.Valid {
		return fmt.Errorf("demo seed script version has incompatible or user-modified state")
	}

	counts := []struct {
		name     string
		query    string
		expected int
	}{
		{"chapters", `SELECT COUNT(*) FROM script_chapters WHERE script_version_id = ?`, 1},
		{"phases", `SELECT COUNT(*) FROM script_phases WHERE script_version_id = ?`, 4},
		{"characters", `SELECT COUNT(*) FROM script_characters WHERE script_version_id = ?`, 2},
		{"clues", `SELECT COUNT(*) FROM script_clues WHERE script_version_id = ?`, 2},
		{"search_points", `SELECT COUNT(*) FROM script_search_points WHERE script_version_id = ?`, 2},
		{"point_clues", `SELECT COUNT(*) FROM script_search_point_clues WHERE script_version_id = ?`, 2},
	}
	for _, count := range counts {
		var actual int
		if err := tx.QueryRowContext(ctx, count.query, DemoScriptVersionID).Scan(&actual); err != nil {
			return fmt.Errorf("validate demo seed %s: %w", count.name, err)
		}
		if actual != count.expected {
			return fmt.Errorf(
				"demo seed %s count = %d, want %d; refusing to overwrite modified data",
				count.name,
				actual,
				count.expected,
			)
		}
	}

	var publicationStatus string
	if err := tx.QueryRowContext(
		ctx,
		`SELECT status FROM script_publications
		 WHERE id = ? AND script_id = ? AND script_version_id = ?
		   AND channel = 'public' AND active_publication_key = ?`,
		DemoPublicationID,
		DemoScriptID,
		DemoScriptVersionID,
		DemoPublication,
	).Scan(&publicationStatus); err != nil {
		return fmt.Errorf("demo seed publication is incomplete: %w", err)
	}
	if publicationStatus != "active" {
		return fmt.Errorf("demo seed publication is not active")
	}
	return nil
}

func murderPolicy() []byte {
	return jsonValue(map[string]any{
		"schema_version": "1.0.0",
		"murder": map[string]any{
			"schema_version":         "1.0.0",
			"default_search_quota":   1,
			"allow_abstain":          true,
			"allow_revote":           true,
			"allow_self_vote":        false,
			"vote_visibility":        "count_only",
			"tie_policy":             "no_elimination",
			"culprit_character_keys": []string{"killer"},
			"voting_character_keys":  []string{"killer", "civilian"},
			"role_factions": map[string]string{
				"killer":   "culprit",
				"civilian": "civilian",
			},
			"role_teams": map[string]string{},
		},
	})
}

func jsonValue(value any) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

func sameBytes(left []byte, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	var result byte
	for index := range left {
		result |= left[index] ^ right[index]
	}
	return result == 0
}

func ValidateSpecIDs() error {
	values := []string{
		DemoOwnerUserID,
		DemoOwnerProfileID,
		DemoRuleTemplateID,
		DemoScriptID,
		DemoScriptVersionID,
		DemoChapterID,
		DemoReadPhaseID,
		DemoOpeningPhaseID,
		DemoSearchPhaseID,
		DemoVotePhaseID,
		DemoKillerCharacterID,
		DemoCivilianCharID,
		DemoClueID,
		DemoSecondClueID,
		DemoSearchPointID,
		DemoSecondSearchPointID,
		DemoPublicationID,
	}
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if err := id.Validate(value); err != nil {
			return fmt.Errorf("invalid demo seed ID %q: %w", value, err)
		}
		if _, exists := seen[value]; exists {
			return fmt.Errorf("duplicate demo seed ID %q", value)
		}
		seen[value] = struct{}{}
	}
	return nil
}
