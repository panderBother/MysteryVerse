import { http } from "../api/http";
import type { RoomMessage } from "../generated/contracts";
import {
  REALTIME_PROTOCOL_VERSION,
  TICKET_SUBPROTOCOL_PREFIX,
  isRealtimeEnvelope,
  type RealtimeEnvelope,
  type RealtimeSubscriptionRequest,
  type RealtimeTicket,
  type RealtimeTicketRequest,
  type MessageAckRequest,
  type ResyncRequest,
  type RoomChatSnapshotPayload,
  type RoomResyncRequestPayload,
  type RoomSnapshotPayload,
} from "./protocol";

export type RealtimeStatus = "idle" | "connecting" | "open" | "retrying" | "closed";

export interface RealtimeSocketLike {
  send(data: string): void;
  close(code?: number, reason?: string): void;
  addEventListener(
    type: "open" | "close" | "error" | "message",
    listener: (event: Event | CloseEvent | MessageEvent<string>) => void,
  ): void;
}

export type RealtimeSocketFactory = (
  url: string,
  protocols: string | string[],
) => RealtimeSocketLike;

export async function issueRealtimeTicket(input: RealtimeTicketRequest): Promise<RealtimeTicket> {
  return http.post<RealtimeTicket>("/realtime/tickets", input);
}

export interface RealtimeClientCallbacks {
  onRoomSnapshot: (payload: RoomSnapshotPayload) => void;
  onChatSnapshot: (payload: RoomChatSnapshotPayload) => void;
  onRoomEvent: (envelope: RealtimeEnvelope) => void;
  onChatMessage: (envelope: RealtimeEnvelope) => void;
  onResync: (reason: string) => void;
  onProtocolError: (message: string) => void;
  onStatus: (status: RealtimeStatus) => void;
  onSessionRevoked?: () => void;
}

interface RealtimeClientOptions {
  ticket: string;
  wsURL: string;
  roomID: string;
  lastRoomSeq: number;
  lastChatSeq: number;
  callbacks: RealtimeClientCallbacks;
  socketFactory?: RealtimeSocketFactory;
}

function isRoomSnapshotPayload(value: unknown): value is RoomSnapshotPayload {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const payload = value as Record<string, unknown>;
  return (
    typeof payload["projection"] === "object" &&
    payload["projection"] !== null &&
    Array.isArray(payload["events"]) &&
    typeof payload["current_seq"] === "number" &&
    typeof payload["has_more"] === "boolean"
  );
}

function isRoomChatSnapshotPayload(value: unknown): value is RoomChatSnapshotPayload {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const payload = value as Record<string, unknown>;
  return (
    Array.isArray(payload["messages"]) &&
    typeof payload["current_chat_seq"] === "number" &&
    typeof payload["has_more"] === "boolean"
  );
}

/**
 * One authorized WebSocket connection. It subscribes only after server.ready,
 * emits authoritative snapshots to the caller, and reports transport status.
 * Delivery is at-least-once; sequencing and snapshot recovery remain explicit.
 */
export class RealtimeSocket {
  private readonly callbacks: RealtimeClientCallbacks;
  private readonly roomID: string;
  private readonly lastRoomSeq: number;
  private readonly lastChatSeq: number;
  private readonly ticket: string;
  private readonly wsURL: string;
  private readonly socket: RealtimeSocketLike;
  private subscribed = false;
  private closed = false;

  constructor(options: RealtimeClientOptions) {
    this.callbacks = options.callbacks;
    this.roomID = options.roomID;
    this.lastRoomSeq = options.lastRoomSeq;
    this.lastChatSeq = options.lastChatSeq;
    this.ticket = options.ticket;
    this.wsURL = options.wsURL;
    this.callbacks.onStatus("connecting");

    const factory: RealtimeSocketFactory =
      options.socketFactory ?? ((url, protocols) => new WebSocket(url, protocols));
    this.socket = factory(this.wsURL, [
      REALTIME_PROTOCOL_VERSION,
      `${TICKET_SUBPROTOCOL_PREFIX}${this.ticket}`,
    ]);

    this.socket.addEventListener("open", () => {
      if (!this.closed) {
        this.callbacks.onStatus("connecting");
      }
    });
    this.socket.addEventListener("message", (event) => {
      const data = "data" in event ? event.data : undefined;
      this.handleMessage(data);
    });
    this.socket.addEventListener("error", () => {
      if (!this.closed) {
        this.callbacks.onProtocolError("The realtime connection failed.");
      }
    });
    this.socket.addEventListener("close", () => {
      if (!this.closed) {
        this.closed = true;
        this.callbacks.onStatus("closed");
      }
    });
  }

  close(): void {
    if (this.closed) {
      return;
    }
    this.closed = true;
    this.callbacks.onStatus("closed");
    this.socket.close(1000, "client_disposed");
  }

  handleSessionRevoked(): void {
    if (this.closed) {
      return;
    }
    this.closed = true;
    this.callbacks.onSessionRevoked?.();
    this.callbacks.onStatus("closed");
    this.socket.close(4003, "session_revoked");
  }

  requestMessageAck(eventID: string): boolean {
    if (this.closed || !this.subscribed) {
      return false;
    }
    const request: MessageAckRequest = {
      event_type: "message.ack",
      schema_version: 1,
      payload: { event_id: eventID },
    };
    try {
      this.socket.send(JSON.stringify(request));
      return true;
    } catch {
      return false;
    }
  }

  requestResync(payload: RoomResyncRequestPayload): boolean {
    if (this.closed || !this.subscribed) {
      return false;
    }
    const request: ResyncRequest = {
      event_type: "resync.request",
      schema_version: 1,
      payload,
    };
    try {
      this.socket.send(JSON.stringify(request));
      return true;
    } catch {
      return false;
    }
  }

  private handleMessage(data: unknown): void {
    if (typeof data !== "string") {
      this.callbacks.onProtocolError("Realtime frames must be text JSON.");
      return;
    }

    let parsed: unknown;
    try {
      parsed = JSON.parse(data);
    } catch {
      this.callbacks.onProtocolError("Realtime returned an invalid JSON frame.");
      return;
    }

    if (!isRealtimeEnvelope(parsed)) {
      this.callbacks.onProtocolError("Realtime returned an invalid envelope.");
      return;
    }

    if (parsed.event_type === "server.error") {
      this.callbacks.onProtocolError("Realtime rejected a subscription.");
      return;
    }

    if (parsed.stream === "system" && parsed.event_type === "session.revoked") {
      this.handleSessionRevoked();
      return;
    }

    if (parsed.stream === "system" && parsed.event_type === "server.ready") {
      if (!this.subscribed) {
        this.subscribed = true;
        this.subscribe();
        this.callbacks.onStatus("open");
      }
      return;
    }

    if (!this.subscribed) {
      this.callbacks.onProtocolError("Received realtime data before server.ready.");
      return;
    }

    if (parsed.stream_id !== this.roomID) {
      this.callbacks.onProtocolError("Realtime stream ID does not match the ticket.");
      return;
    }

    if (parsed.event_type === "room.snapshot") {
      if (!isRoomSnapshotPayload(parsed.payload)) {
        this.callbacks.onProtocolError("Room snapshot payload is invalid.");
        return;
      }
      this.callbacks.onRoomSnapshot(parsed.payload);
      return;
    }

    if (parsed.event_type === "room_chat.snapshot") {
      if (!isRoomChatSnapshotPayload(parsed.payload)) {
        this.callbacks.onProtocolError("Room chat snapshot payload is invalid.");
        return;
      }
      this.callbacks.onChatSnapshot(parsed.payload);
      return;
    }

    if (parsed.stream === "room") {
      this.callbacks.onRoomEvent(parsed);
      return;
    }

    if (parsed.stream === "room_chat" && parsed.event_type === "room.message_received") {
      if (!isRoomMessage(parsed.payload)) {
        this.callbacks.onProtocolError("Room chat payload is invalid.");
        return;
      }
      this.callbacks.onChatMessage(parsed);
      return;
    }

    this.callbacks.onProtocolError("Realtime envelope is not supported by this room client.");
  }

  private subscribe(): void {
    const roomRequest: RealtimeSubscriptionRequest = {
      event_type: "room.subscribe",
      schema_version: 1,
      payload: {
        room_id: this.roomID,
        last_room_seq: this.lastRoomSeq,
        protocol_version: REALTIME_PROTOCOL_VERSION,
      },
    };
    this.socket.send(JSON.stringify(roomRequest));

    const chatRequest: RealtimeSubscriptionRequest = {
      event_type: "room_chat.subscribe",
      schema_version: 1,
      payload: {
        room_id: this.roomID,
        last_chat_seq: this.lastChatSeq,
        protocol_version: REALTIME_PROTOCOL_VERSION,
      },
    };
    this.socket.send(JSON.stringify(chatRequest));
  }
}

function isRoomMessage(value: unknown): value is RoomMessage {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const message = value as Record<string, unknown>;
  return (
    typeof message["message_id"] === "string" &&
    typeof message["chat_seq"] === "number" &&
    typeof message["text"] === "string"
  );
}
