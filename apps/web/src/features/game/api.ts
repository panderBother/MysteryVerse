import { http } from "../../api/http";
import type {
  ClueID,
  GameSnapshotResponse,
  GameID,
  PlayerID,
  Room,
  RoomMember,
  ScriptVersionID,
  Timestamp,
  UserID,
} from "../../generated/contracts";

export interface GameViewer {
  player_id: PlayerID;
  role_id: string;
}

export interface GamePhase {
  key: string;
  type: "read" | "opening" | "search" | "discussion" | "vote" | "settlement";
  title: string;
  started_at: Timestamp;
  deadline_at: Timestamp | null;
  paused: boolean;
}

export interface GamePlayer {
  player_id: PlayerID;
  seat_no: number;
  display_name: string;
  status: string;
  reading_complete: boolean;
}

export interface GameProjection {
  game_id: GameID;
  room_id: string;
  game_type: string;
  status: "running" | "paused" | "completed" | "aborted";
  state_version: number;
  event_seq: number;
  viewer: GameViewer;
  phase: GamePhase;
  players: GamePlayer[];
  public_state: Record<string, unknown>;
  private_state: Record<string, unknown>;
  available_actions: string[];
  viewer_capabilities: string[];
}

export interface RoleView {
  player_id: PlayerID;
  role_id: string;
  character_id: string;
  display_name: string;
  faction: string;
  team?: string;
  private_script: string;
  public_profile: string;
  goals: string[];
  search_quota: {
    used: number;
    remaining: number;
  };
  available_actions: string[];
}

export interface ClueView {
  clue_id: ClueID;
  title: string;
  body: string;
  visibility: string;
  revealed_at: Timestamp;
  source_point_id: string;
}

export interface SearchPointView {
  point_id: string;
  name: string;
  description: string;
  state: string;
  remaining_global_uses: number | null;
  can_search: boolean;
}

export interface SearchPointsView {
  search_points: SearchPointView[];
  viewer_remaining_searches: number;
}

export interface VoteView {
  round_key: string;
  voter_player_id: PlayerID;
  target_player_id?: PlayerID;
  abstain: boolean;
}

export interface VotesView {
  round_key: string;
  submitted_count: number;
  required_count: number;
  revealed: boolean;
  tally: Record<string, number>;
  votes: VoteView[];
}

export interface ActionResult {
  intent_id?: string;
  status?: string;
  result_code: string;
  summary?: Record<string, unknown>;
  state_version: number;
  event_seq: number;
  vote?: VoteView;
  progress?: {
    submitted: number;
    required: number;
  };
}

export interface ResultView {
  result_id: string;
  status: string;
  result_code: string;
  winner_team: string;
  summary: Record<string, unknown>;
  result_hash: string;
  revealed_roles: Array<{
    player_id: PlayerID;
    role_id: string;
    character_id: string;
    role_name: string;
    faction_key: string;
  }>;
  ai_review_status: string;
}

export interface LeaveGameResult {
  player_id: PlayerID;
  status: string;
  room_status?: string;
  new_host_user_id?: UserID;
  state_version: number;
  event_seq: number;
}

export interface RematchCandidate {
  player_id: PlayerID;
  user_id: UserID;
  display_name: string;
  previous_status: string;
  candidate_status: "host" | "candidate";
}

export interface RematchResult {
  source_game_id: GameID;
  room: Room;
  host: RoomMember;
  participant_candidates: RematchCandidate[];
  room_event_seq: number;
  replay: boolean;
}

export function getGameProjection(gameID: string): Promise<GameProjection> {
  return http.get<GameProjection>(`/games/${gameID}/projection`);
}

export function getGameSnapshot(
  gameID: string,
  options: {
    afterSeq?: number;
    limit?: number;
  } = {},
): Promise<GameSnapshotResponse> {
  const params = new URLSearchParams();
  if (options.afterSeq !== undefined) {
    params.set("after_seq", String(options.afterSeq));
  }
  if (options.limit !== undefined) {
    params.set("limit", String(options.limit));
  }
  const query = params.size > 0 ? `?${params.toString()}` : "";
  return http.get<GameSnapshotResponse>(`/games/${gameID}/snapshot${query}`);
}

export function getMyRole(gameID: string): Promise<RoleView> {
  return http.get<RoleView>(`/games/${gameID}/murder/me`);
}

export function getClues(gameID: string): Promise<{ items: ClueView[]; next_cursor: null }> {
  return http.get<{ items: ClueView[]; next_cursor: null }>(`/games/${gameID}/murder/clues`);
}

export function getSearchPoints(gameID: string): Promise<SearchPointsView> {
  return http.get<SearchPointsView>(`/games/${gameID}/murder/search-points`);
}

export function getVotes(gameID: string, roundKey?: string): Promise<VotesView> {
  const query = roundKey ? `?round_key=${encodeURIComponent(roundKey)}` : "";
  return http.get<VotesView>(`/games/${gameID}/murder/votes${query}`);
}

export function completeReading(gameID: string, expectedVersion: number): Promise<ActionResult> {
  return http.post<ActionResult>(`/games/${gameID}/murder/reading-complete`, {
    expected_version: expectedVersion,
  });
}

export function advancePhase(gameID: string, expectedVersion: number): Promise<ActionResult> {
  return http.post<ActionResult>(`/games/${gameID}/advance-phase`, {
    expected_version: expectedVersion,
  });
}

export function searchClue(
  gameID: string,
  input: {
    search_point_id: string;
    expected_version: number;
    client_request_id: string;
  },
): Promise<ActionResult> {
  return http.post<ActionResult>(`/games/${gameID}/murder/searches`, input);
}

export function submitVote(
  gameID: string,
  input: {
    target_player_id: PlayerID;
    abstain: boolean;
    expected_version: number;
    client_request_id: string;
    round_key: string;
  },
): Promise<ActionResult> {
  return http.post<ActionResult>(`/games/${gameID}/murder/votes`, input);
}

export function pauseGame(gameID: string, expectedVersion: number): Promise<ActionResult> {
  return http.post<ActionResult>(`/games/${gameID}/pause`, {
    expected_version: expectedVersion,
  });
}

export function resumeGame(gameID: string, expectedVersion: number): Promise<ActionResult> {
  return http.post<ActionResult>(`/games/${gameID}/resume`, {
    expected_version: expectedVersion,
  });
}

export function getGameResult(gameID: string): Promise<ResultView> {
  return http.get<ResultView>(`/games/${gameID}/result`);
}

export function leaveGame(gameID: string): Promise<LeaveGameResult> {
  return http.post<LeaveGameResult>(`/games/${gameID}/leave`, {});
}

export function requestRematch(
  gameID: string,
  options?: {
    idempotencyKey?: string;
  },
): Promise<RematchResult> {
  return http.post<RematchResult>(`/games/${gameID}/rematch`, {}, options);
}

export type { ScriptVersionID };
