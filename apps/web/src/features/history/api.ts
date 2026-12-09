import { http } from "../../api/http";
import type { GameID, ScriptVersionID, Timestamp } from "../../generated/contracts";

export interface HistoryRole {
  character_id: string;
  role_name: string;
  faction_key: string;
}

export interface HistoryStats {
  total_games: number;
  completed_games: number;
  wins: number;
  losses: number;
  draws: number;
}

export interface HistoryListItem {
  game_id: GameID;
  room_id: string;
  game_type: string;
  game_status: string;
  script_id: string;
  script_title: string;
  script_version_id: ScriptVersionID;
  result_code: string;
  winner_team: string;
  my_faction: string | null;
  my_team: string | null;
  outcome: "win" | "loss" | "draw" | "unknown";
  player_count: number;
  started_at: Timestamp;
  finished_at: Timestamp;
  duration_seconds: number | null;
}

export interface HistoryListResponse {
  items: HistoryListItem[];
  page: number;
  page_size: number;
  total: number;
  stats: HistoryStats;
}

export interface HistoryPlayer {
  player_id: string;
  display_name: string;
  seat_no: number;
  status: string;
  role: HistoryRole | null;
}

export interface HistoryDetailResponse {
  game_id: GameID;
  room_id: string;
  game_type: string;
  game_status: string;
  script_id: string;
  script_title: string;
  script_version_id: ScriptVersionID;
  result_id: string;
  result_code: string;
  winner_team: string;
  summary: Record<string, unknown>;
  my_player_id: string;
  my_role: HistoryRole | null;
  players: HistoryPlayer[];
  started_at: Timestamp;
  finished_at: Timestamp;
  settled_at: Timestamp;
  duration_seconds: number | null;
  outcome: "win" | "loss" | "draw" | "unknown";
}

export interface HistoryPageQuery {
  page?: number;
  pageSize?: number;
}

export function getHistory({
  page,
  pageSize,
}: HistoryPageQuery = {}): Promise<HistoryListResponse> {
  const params = new URLSearchParams();
  if (page !== undefined) {
    params.set("page", String(page));
  }
  if (pageSize !== undefined) {
    params.set("page_size", String(pageSize));
  }
  const query = params.size > 0 ? `?${params.toString()}` : "";
  return http.get<HistoryListResponse>(`/me/history${query}`);
}

export function getHistoryDetail(gameID: string): Promise<HistoryDetailResponse> {
  return http.get<HistoryDetailResponse>(`/me/history/${encodeURIComponent(gameID)}`);
}
