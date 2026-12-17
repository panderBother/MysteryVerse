import { http } from "../../api/http";
import type {
  CharacterID,
  CharacterRoleClass,
  GameType,
  ScriptCatalogItem,
  ScriptID,
  ScriptVersionID,
  Timestamp,
  Ulid,
} from "../../generated/contracts";

export interface ScriptCatalogPage {
  items: ScriptCatalogItem[];
  next_cursor: string | null;
}

export function listPublishedScripts(): Promise<ScriptCatalogPage> {
  return http.get<ScriptCatalogPage>("/scripts?game_type=script_murder&limit=20");
}

export interface PublicScript {
  script_id: ScriptID;
  public_slug?: string | null;
  title: string;
  summary?: string | null;
  game_type: GameType;
  source_kind: string;
  rights_type: string;
  status: string;
  cover_asset_uri?: string | null;
  language: string;
  content_rating: string;
  min_players: number;
  max_players: number;
  duration_minutes: number;
  difficulty: string;
  ai_assisted_ratio_bp: number;
  created_at: Timestamp;
  updated_at: Timestamp;
}

export interface PublicScriptVersion {
  version_id: ScriptVersionID;
  script_id: ScriptID;
  version_no: number;
  version_kind: string;
  status: string;
  schema_version: string;
  validation_status: string;
  blocking_issue_count: number;
  created_at: Timestamp;
  frozen_at?: Timestamp | null;
  published_at?: Timestamp | null;
  row_version: number;
}

export interface PublicCharacterPreview {
  character_id: CharacterID;
  character_key?: string;
  display_name: string;
  role_class: CharacterRoleClass;
  public_profile: string;
  public_goals: string[];
  sort_order: number;
}

export interface PublicSearchPointPreview {
  search_point_id: Ulid;
  title: string;
  public_description: string;
  max_searches: number;
}

export interface PublicScriptContent {
  characters: PublicCharacterPreview[];
  search_points: PublicSearchPointPreview[];
}

export interface PublicScriptDetail {
  script: PublicScript;
  version: PublicScriptVersion;
  content: PublicScriptContent;
}

export function getPublicScriptDetail(scriptID: string): Promise<PublicScriptDetail> {
  return http.get<PublicScriptDetail>(`/scripts/${encodeURIComponent(scriptID)}`);
}
