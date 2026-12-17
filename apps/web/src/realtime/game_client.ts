import {
  REALTIME_PROTOCOL_VERSION,
  isRealtimeEnvelope,
  type GameEventView,
  type GameSnapshotPayload,
  type GameSubscriptionRequest,
  type AIStreamChunkPayload,
  type AIStreamSnapshotPayload,
  type AIStreamSubscriptionRequest,
  type GameResyncRequestPayload,
  type HeartbeatRequest,
  type RealtimeEnvelope,
  type MessageAckRequest,
  type ResyncRequest,
} from "./protocol";
import type { RealtimeSocketFactory, RealtimeSocketLike, RealtimeStatus } from "./client";

export type { RealtimeSocketFactory, RealtimeStatus };

export interface GameRealtimeCallbacks {
  onSnapshot: (payload: GameSnapshotPayload) => void;
  onEvent: (envelope: RealtimeEnvelope) => void;
  onAIStream?: (envelope: RealtimeEnvelope, payload: AIStreamChunkPayload) => void;
  onResync: (reason: string) => void;
  onProtocolError: (message: string) => void;
  onStatus: (status: RealtimeStatus) => void;
  onSessionRevoked?: () => void;
}

export interface GameRealtimeSocketOptions {
  ticket: string;
  wsURL: string;
  gameID: string;
  lastGameSeq: number;
  lastStateVersion: number;
  aiRunID?: string;
  callbacks: GameRealtimeCallbacks;
  socketFactory?: RealtimeSocketFactory;
  /** Optional override for deterministic tests. Defaults to 20 seconds. */
  heartbeatIntervalMs?: number;
}

function isGameSnapshotPayload(value: unknown): value is GameSnapshotPayload {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const payload = value as Record<string, unknown>;
  return (
    typeof payload["projection"] === "object" &&
    payload["projection"] !== null &&
    Array.isArray(payload["events"]) &&
    typeof payload["current_seq"] === "number" &&
    typeof payload["state_version"] === "number" &&
    typeof payload["has_more"] === "boolean" &&
    typeof payload["requires_snapshot"] === "boolean"
  );
}

function isGameEvent(value: unknown): value is GameEventView {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const event = value as Record<string, unknown>;
  return (
    typeof event["event_id"] === "string" &&
    typeof event["event_type"] === "string" &&
    event["stream"] === "game" &&
    typeof event["stream_id"] === "string" &&
    typeof event["seq"] === "number" &&
    typeof event["schema_version"] === "number" &&
    typeof event["game_id"] === "string" &&
    typeof event["timestamp"] === "string" &&
    typeof event["payload"] === "object" &&
    event["payload"] !== null
  );
}

/**
 * One game-scoped socket. Subscriptions start only after server.ready, and all
 * snapshot payloads remain server-projected for the ticketed viewer.
 */
export class GameRealtimeSocket {
  private readonly callbacks: GameRealtimeCallbacks;
  private readonly gameID: string;
  private readonly lastGameSeq: number;
  private readonly lastStateVersion: number;
  private readonly aiRunID: string | undefined;
  private readonly heartbeatIntervalMs: number | undefined;
  private readonly ticket: string;
  private readonly wsURL: string;
  private readonly socket: RealtimeSocketLike;
  private gameSubscribed = false;
  private aiSubscribed = false;
  private closed = false;
  private heartbeatTimer: number | undefined;

  constructor(options: GameRealtimeSocketOptions) {
    this.callbacks = options.callbacks;
    this.gameID = options.gameID;
    this.lastGameSeq = options.lastGameSeq;
    this.lastStateVersion = options.lastStateVersion;
    this.aiRunID = options.aiRunID;
    this.heartbeatIntervalMs = options.heartbeatIntervalMs;
    this.ticket = options.ticket;
    this.wsURL = options.wsURL;
    this.callbacks.onStatus("connecting");

    const factory: RealtimeSocketFactory =
      options.socketFactory ?? ((url, protocols) => new WebSocket(url, protocols));
    this.socket = factory(this.wsURL, [REALTIME_PROTOCOL_VERSION, `mvws.ticket.${this.ticket}`]);

    this.socket.addEventListener("message", (event) => {
      const data = "data" in event ? event.data : undefined;
      this.handleMessage(data);
    });
    this.socket.addEventListener("error", () => {
      if (!this.closed) {
        this.callbacks.onProtocolError("The game realtime connection failed.");
      }
    });
    this.socket.addEventListener("close", () => {
      this.clearHeartbeat();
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
    this.clearHeartbeat();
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
    if (this.closed || !this.isSubscribed()) {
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

  requestResync(payload: GameResyncRequestPayload): boolean {
    if (this.closed || !this.isSubscribed()) {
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
      this.callbacks.onProtocolError("Game realtime frames must be text JSON.");
      return;
    }

    let parsed: unknown;
    try {
      parsed = JSON.parse(data);
    } catch {
      this.callbacks.onProtocolError("Game realtime returned an invalid JSON frame.");
      return;
    }

    if (!isRealtimeEnvelope(parsed)) {
      this.callbacks.onProtocolError("Game realtime returned an invalid envelope.");
      return;
    }

    if (parsed.event_type === "server.error") {
      this.callbacks.onProtocolError("Game realtime rejected the subscription.");
      return;
    }

    if (parsed.stream === "system" && parsed.event_type === "session.revoked") {
      this.handleSessionRevoked();
      return;
    }

    if (parsed.stream === "system" && parsed.event_type === "server.ready") {
      if (!this.isSubscribed()) {
        this.gameSubscribed = true;
        this.subscribe();
        this.callbacks.onStatus("open");
      }
      return;
    }

    if (!this.isSubscribed()) {
      this.callbacks.onProtocolError("Received game realtime data before server.ready.");
      return;
    }

    if (parsed.stream === "ai_stream") {
      this.handleAIStream(parsed);
      return;
    }

    if (parsed.stream_id !== this.gameID) {
      this.callbacks.onProtocolError("Game realtime stream ID does not match the ticket.");
      return;
    }

    if (parsed.event_type === "game.snapshot") {
      if (!isGameSnapshotPayload(parsed.payload)) {
        this.callbacks.onProtocolError("Game snapshot payload is invalid.");
        return;
      }
      if (
        parsed.payload.projection.game_id !== this.gameID ||
        !parsed.payload.events.every(isGameEvent)
      ) {
        this.callbacks.onProtocolError("Game snapshot identity is invalid.");
        return;
      }
      this.callbacks.onSnapshot(parsed.payload);
      return;
    }

    if (parsed.stream === "system" && parsed.event_type === "heartbeat.pong") {
      return;
    }

    if (parsed.stream === "game" && isGameEvent(parsed)) {
      if (parsed.game_id !== this.gameID) {
        this.callbacks.onProtocolError("Game event identity does not match the ticket.");
        return;
      }
      this.callbacks.onEvent(parsed);
      return;
    }

    this.callbacks.onProtocolError("Game realtime envelope is not supported.");
  }

  private handleAIStream(envelope: RealtimeEnvelope): void {
    if (envelope.stream_id !== this.aiRunID || envelope.game_id !== this.gameID) {
      this.callbacks.onProtocolError("AI stream identity does not match the ticket.");
      return;
    }
    if (envelope.event_type === "ai_stream.snapshot") {
      const payload = envelope.payload as AIStreamSnapshotPayload | null;
      if (
        !payload ||
        typeof payload.current_seq !== "number" ||
        typeof payload.has_more !== "boolean"
      ) {
        this.callbacks.onProtocolError("AI stream snapshot payload is invalid.");
        return;
      }
      this.aiSubscribed = true;
      this.notifyOpen();
      return;
    }
    if (envelope.event_type === "ai.stream.chunk") {
      const payload = envelope.payload as AIStreamChunkPayload | null;
      if (
        !payload ||
        typeof payload.chunk_index !== "number" ||
        typeof payload.done !== "boolean"
      ) {
        this.callbacks.onProtocolError("AI stream chunk payload is invalid.");
        return;
      }
      this.callbacks.onAIStream?.(envelope, payload);
      return;
    }
    this.callbacks.onProtocolError("AI stream envelope is not supported.");
  }

  private notifyOpen(): void {
    if (!this.gameSubscribed || (this.aiRunID !== undefined && !this.aiSubscribed)) {
      return;
    }
    this.callbacks.onStatus("open");
  }

  private isSubscribed(): boolean {
    return this.gameSubscribed && (this.aiRunID === undefined || this.aiSubscribed);
  }

  private subscribe(): void {
    const request: GameSubscriptionRequest = {
      event_type: "game.subscribe",
      schema_version: 1,
      payload: {
        game_id: this.gameID,
        last_game_seq: this.lastGameSeq,
        last_state_version: this.lastStateVersion,
        protocol_version: REALTIME_PROTOCOL_VERSION,
      },
    };
    this.socket.send(JSON.stringify(request));

    if (this.aiRunID !== undefined) {
      const aiRequest: AIStreamSubscriptionRequest = {
        event_type: "ai_stream.subscribe",
        schema_version: 1,
        payload: {
          game_id: this.gameID,
          ai_run_id: this.aiRunID,
          protocol_version: REALTIME_PROTOCOL_VERSION,
        },
      };
      this.socket.send(JSON.stringify(aiRequest));
    }
    this.scheduleHeartbeat();
  }

  private scheduleHeartbeat(): void {
    this.clearHeartbeat();
    const intervalMs = this.heartbeatIntervalMs ?? 20_000;
    this.heartbeatTimer = window.setInterval(() => {
      if (this.closed || !this.isSubscribed()) {
        return;
      }
      const request: HeartbeatRequest = {
        event_type: "heartbeat.ping",
        schema_version: 1,
        payload: {},
      };
      this.socket.send(JSON.stringify(request));
    }, intervalMs);
  }

  private clearHeartbeat(): void {
    if (this.heartbeatTimer !== undefined) {
      window.clearInterval(this.heartbeatTimer);
      this.heartbeatTimer = undefined;
    }
  }
}
