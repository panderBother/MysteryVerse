import { http } from "../../api/http";
import type {
  GameID,
  GameType,
  Room,
  RoomCreateRequest,
  RoomCreateResponse,
  RoomJoinRequest,
  RoomJoinResponse,
  RoomLeaveResponse,
  RoomMessage,
  RoomMember,
  RoomProjection,
  RoomReadyResponse,
  RoomStatus,
  RoomVisibility,
  ScriptVersionID,
  Timestamp,
  Ulid,
} from "../../generated/contracts";

export interface PublicRoomCard {
  room_id: string;
  game_type: GameType;
  script_title: string;
  host_public_name: string;
  players: number;
  capacity: number;
  visibility: RoomVisibility;
  has_password: boolean;
  status: string;
}

interface PublicRoomPage {
  items: PublicRoomCard[];
  next_cursor: string | null;
}

export interface RoomMessagePage {
  items: RoomMessage[];
  next_cursor: number | null;
}

export interface RoomEventView {
  event_id: string;
  event_type: string;
  stream: string;
  stream_id: string;
  seq: number;
  schema_version: number;
  actor_type: string | null;
  actor_id: string | null;
  timestamp: Timestamp;
  payload: {
    schema_version?: string;
    game_id?: GameID;
    [key: string]: unknown;
  };
}

export interface RoomEventPage {
  events: RoomEventView[];
  current_seq: number;
  has_more: boolean;
}

export interface SendMessageResult {
  message: RoomMessage;
  event_id: string;
  chat_seq: number;
}

export interface GameStartResult {
  game_id: GameID;
  room_status: string;
  state_version: number;
  game_event_seq: number;
  engine_version: string;
  game_type: GameType;
}

export type HostAction = "kick" | "transfer_host" | "close";

export interface HostActionResult {
  accepted_action: HostAction;
  room_status: RoomStatus;
  members?: RoomMember[];
  room_event_seq: number;
  requires_confirmation: boolean;
}

export function listPublicRooms(): Promise<PublicRoomPage> {
  return http.get<PublicRoomPage>("/rooms?limit=20");
}

export function getRoomProjection(roomID: string): Promise<RoomProjection> {
  return http.get<RoomProjection>(`/rooms/${roomID}`);
}

export function createRoom(input: RoomCreateRequest): Promise<RoomCreateResponse> {
  return http.post<RoomCreateResponse>("/rooms", input);
}

export function joinRoom(roomID: string, input: RoomJoinRequest): Promise<RoomJoinResponse> {
  return http.post<RoomJoinResponse>(`/rooms/${roomID}/join`, input);
}

export function setRoomReady(
  roomID: string,
  ready: boolean,
  expectedRoomEventSeq: number,
): Promise<RoomReadyResponse> {
  return http.post<RoomReadyResponse>(`/rooms/${roomID}/ready`, {
    ready,
    expected_room_event_seq: expectedRoomEventSeq,
  });
}

export function leaveRoom(
  roomID: string,
  expectedRoomEventSeq: number,
): Promise<RoomLeaveResponse> {
  return http.post<RoomLeaveResponse>(`/rooms/${roomID}/leave`, {
    reason: "player_left",
    expected_room_event_seq: expectedRoomEventSeq,
  });
}

export function listRoomMessages(roomID: string): Promise<RoomMessagePage> {
  return http.get<RoomMessagePage>(`/rooms/${roomID}/messages?limit=50`);
}

export function sendRoomMessage(
  roomID: string,
  input: { client_message_id: Ulid; text: string },
): Promise<SendMessageResult> {
  return http.post<SendMessageResult>(`/rooms/${roomID}/messages`, input);
}

export function listRoomEvents(roomID: string, afterSeq = 0): Promise<RoomEventPage> {
  return http.get<RoomEventPage>(`/rooms/${roomID}/events?after_seq=${afterSeq}&limit=200`);
}

export function startRoomGame(
  roomID: string,
  input: {
    expected_room_event_seq: number;
    content_version_id: ScriptVersionID;
    rules_ack: true;
  },
): Promise<GameStartResult> {
  return http.post<GameStartResult>(`/rooms/${roomID}/start`, input);
}

export function applyRoomHostAction(
  roomID: string,
  input: {
    action: HostAction;
    target_member_id?: Ulid;
    reason?: string;
    expected_room_event_seq: number;
  },
): Promise<HostActionResult> {
  return http.post<HostActionResult>(`/rooms/${roomID}/host-actions`, input);
}

export type { Room };
