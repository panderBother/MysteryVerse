import type { RoomMessage, RoomProjection, Timestamp } from "../generated/contracts";
import type { GameProjection } from "../features/game/api";

export const REALTIME_PROTOCOL_VERSION = "mvws.v1";
export const TICKET_SUBPROTOCOL_PREFIX = "mvws.ticket.";

export type RealtimeStream = "system" | "room" | "room_chat" | "game" | "ai_progress" | "ai_stream";

export interface RealtimeTicketRequest {
  room_id: string;
  game_id?: string;
  ai_run_id?: string;
  last_room_seq?: number;
  last_game_seq?: number;
  protocol_version: typeof REALTIME_PROTOCOL_VERSION;
}

export interface RealtimeTicket {
  ticket: string;
  ws_url: string;
  expires_at: Timestamp;
  connection_id_hint: string;
}

export interface RealtimeEnvelope {
  event_id: string;
  event_type: string;
  stream: RealtimeStream;
  stream_id: string;
  seq: number;
  schema_version: number;
  game_id?: string;
  timestamp: Timestamp;
  payload: unknown;
}

export interface RoomEventSnapshotItem {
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
    game_id?: string;
    [key: string]: unknown;
  };
}

export interface RoomSnapshotPayload {
  projection: RoomProjection;
  events: RoomEventSnapshotItem[];
  current_seq: number;
  has_more: boolean;
}

export interface RoomChatSnapshotPayload {
  messages: RoomMessage[];
  current_chat_seq: number;
  has_more: boolean;
}

export interface GameEventView {
  event_id: string;
  event_type: string;
  stream: "game";
  stream_id: string;
  seq: number;
  schema_version: number;
  game_id: string;
  timestamp: Timestamp;
  payload: Record<string, unknown>;
}

export interface GameSnapshotPayload {
  projection: GameProjection;
  events: GameEventView[];
  current_seq: number;
  state_version: number;
  has_more: boolean;
  requires_snapshot: boolean;
}

export interface RealtimeSubscriptionRequest {
  event_type: "room.subscribe" | "room_chat.subscribe";
  schema_version: 1;
  payload: {
    room_id: string;
    last_room_seq?: number;
    last_chat_seq?: number;
    protocol_version: typeof REALTIME_PROTOCOL_VERSION;
  };
}

export interface AIStreamSubscriptionRequest {
  event_type: "ai_stream.subscribe";
  schema_version: 1;
  payload: {
    game_id: string;
    ai_run_id: string;
    protocol_version: typeof REALTIME_PROTOCOL_VERSION;
  };
}

export interface AIStreamSnapshotPayload {
  current_seq: number;
  has_more: boolean;
}

export interface AIStreamChunkPayload {
  chunk_index: number;
  text?: string;
  done: boolean;
  finish_reason?: "stop" | "length" | "error" | "cancelled";
}

export interface GameSubscriptionRequest {
  event_type: "game.subscribe";
  schema_version: 1;
  payload: {
    game_id: string;
    last_game_seq?: number;
    last_state_version?: number;
    protocol_version: typeof REALTIME_PROTOCOL_VERSION;
  };
}

export interface RoomResyncRequestPayload {
  room_id: string;
  last_room_seq: number;
  last_room_chat_seq: number;
  reason: string;
}

export interface GameResyncRequestPayload {
  game_id: string;
  last_game_seq: number;
  last_state_version: number;
  reason: string;
}

export type ResyncRequestPayload = RoomResyncRequestPayload | GameResyncRequestPayload;

export interface ResyncRequest {
  event_type: "resync.request";
  schema_version: 1;
  payload: ResyncRequestPayload;
}

export interface MessageAckRequest {
  event_type: "message.ack";
  schema_version: 1;
  payload: {
    event_id: string;
  };
}

export interface HeartbeatRequest {
  event_type: "heartbeat.ping";
  schema_version: 1;
  payload: {
    client_time?: string;
  };
}

export function isRealtimeEnvelope(value: unknown): value is RealtimeEnvelope {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const record = value as Record<string, unknown>;
  return (
    typeof record["event_id"] === "string" &&
    typeof record["event_type"] === "string" &&
    typeof record["stream"] === "string" &&
    typeof record["stream_id"] === "string" &&
    typeof record["seq"] === "number" &&
    typeof record["payload"] !== "undefined"
  );
}
