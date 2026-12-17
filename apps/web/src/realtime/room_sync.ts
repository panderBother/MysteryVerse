import {
  RealtimeSocket,
  issueRealtimeTicket,
  type RealtimeClientCallbacks,
  type RealtimeSocketFactory,
} from "./client";
import { EventSequencer } from "./sequencer";

interface RealtimeSequences {
  room: number;
  chat: number;
}

interface RoomRealtimeSyncOptions {
  roomID: string;
  getSequences: () => RealtimeSequences;
  issueTicket?: typeof issueRealtimeTicket;
  socketFactory?: RealtimeSocketFactory;
  initialRetryDelayMs?: number;
  maximumRetryDelayMs?: number;
  callbacks: RealtimeClientCallbacks;
}

/**
 * Owns the room connection lifecycle. Each reconnect obtains a fresh ticket,
 * subscribes from the last observed sequence, and falls back to exponential
 * retry. The caller still refreshes REST projections after any event.
 */
export class RoomRealtimeSync {
  private readonly roomID: string;
  private readonly getSequences: () => RealtimeSequences;
  private readonly issueTicket: typeof issueRealtimeTicket;
  private readonly socketFactory: RealtimeSocketFactory | undefined;
  private readonly callbacks: RealtimeClientCallbacks;
  private readonly roomSequencer = new EventSequencer();
  private readonly chatSequencer = new EventSequencer();
  private readonly initialRetryDelayMs: number;
  private readonly maximumRetryDelayMs: number;

  private client: RealtimeSocket | null = null;
  private retryTimer: number | null = null;
  private nextRetryDelayMs: number;
  private disposed = false;
  private started = false;
  private roomResyncPending = false;
  private chatResyncPending = false;

  constructor(options: RoomRealtimeSyncOptions) {
    if (options.roomID.length === 0) {
      throw new Error("roomID is required.");
    }
    if (options.initialRetryDelayMs !== undefined && options.initialRetryDelayMs <= 0) {
      throw new Error("initialRetryDelayMs must be positive.");
    }
    if (options.maximumRetryDelayMs !== undefined && options.maximumRetryDelayMs <= 0) {
      throw new Error("maximumRetryDelayMs must be positive.");
    }

    this.roomID = options.roomID;
    this.getSequences = options.getSequences;
    this.issueTicket = options.issueTicket ?? issueRealtimeTicket;
    this.socketFactory = options.socketFactory;
    this.callbacks = options.callbacks;
    this.initialRetryDelayMs = options.initialRetryDelayMs ?? 1_000;
    this.maximumRetryDelayMs = options.maximumRetryDelayMs ?? 15_000;
    this.nextRetryDelayMs = this.initialRetryDelayMs;
  }

  start(): void {
    if (this.started) {
      return;
    }
    this.started = true;
    void this.connect();
  }

  dispose(): void {
    this.disposed = true;
    this.clearRetryTimer();
    this.client?.close();
    this.client = null;
    this.callbacks.onStatus("closed");
  }

  private async connect(): Promise<void> {
    if (this.disposed) {
      return;
    }

    const sequences = this.getSequences();
    this.roomSequencer.reset(sequences.room);
    this.chatSequencer.reset(sequences.chat);

    try {
      const ticket = await this.issueTicket({
        room_id: this.roomID,
        last_room_seq: sequences.room,
        protocol_version: "mvws.v1",
      });
      if (this.disposed) {
        return;
      }

      this.client = new RealtimeSocket({
        ticket: ticket.ticket,
        wsURL: ticket.ws_url,
        roomID: this.roomID,
        lastRoomSeq: sequences.room,
        lastChatSeq: sequences.chat,
        ...(this.socketFactory ? { socketFactory: this.socketFactory } : {}),
        callbacks: {
          onRoomSnapshot: (payload) => {
            this.roomResyncPending = false;
            this.roomSequencer.reset(payload.current_seq);
            this.callbacks.onRoomSnapshot(payload);
          },
          onChatSnapshot: (payload) => {
            this.chatResyncPending = false;
            this.chatSequencer.reset(payload.current_chat_seq);
            this.callbacks.onChatSnapshot(payload);
          },
          onRoomEvent: (envelope) => {
            const result = this.roomSequencer.accept(envelope.seq, envelope.event_id);
            if (result === "gap") {
              this.callbacks.onResync(`Room event gap detected at ${envelope.seq}.`);
              if (!this.roomResyncPending) {
                this.roomResyncPending = true;
                const sequences = this.getSequences();
                if (
                  !this.client?.requestResync({
                    room_id: this.roomID,
                    last_room_seq: sequences.room,
                    last_room_chat_seq: sequences.chat,
                    reason: "room_seq_gap",
                  })
                ) {
                  this.client?.close();
                }
              }
              return;
            }
            if (result === "accepted") {
              this.callbacks.onRoomEvent(envelope);
              this.client?.requestMessageAck(envelope.event_id);
            }
          },
          onChatMessage: (envelope) => {
            const result = this.chatSequencer.accept(envelope.seq, envelope.event_id);
            if (result === "gap") {
              this.callbacks.onResync(`Room chat gap detected at ${envelope.seq}.`);
              if (!this.chatResyncPending) {
                this.chatResyncPending = true;
                const sequences = this.getSequences();
                if (
                  !this.client?.requestResync({
                    room_id: this.roomID,
                    last_room_seq: sequences.room,
                    last_room_chat_seq: sequences.chat,
                    reason: "room_chat_seq_gap",
                  })
                ) {
                  this.client?.close();
                }
              }
              return;
            }
            if (result === "accepted") {
              this.callbacks.onChatMessage(envelope);
              this.client?.requestMessageAck(envelope.event_id);
            }
          },
          onResync: (reason) => {
            this.callbacks.onResync(reason);
          },
          onSessionRevoked: () => {
            this.disposed = true;
            this.clearRetryTimer();
            this.client = null;
          },
          onProtocolError: (message) => {
            this.callbacks.onProtocolError(message);
          },
          onStatus: (status) => {
            if (status === "open") {
              this.nextRetryDelayMs = this.initialRetryDelayMs;
            }
            if (status === "closed") {
              this.roomResyncPending = false;
              this.chatResyncPending = false;
            }
            this.callbacks.onStatus(
              status === "connecting" && this.started ? "connecting" : status,
            );
            if (status === "closed" && !this.disposed) {
              this.scheduleRetry();
            }
          },
        },
      });
    } catch (error) {
      if (this.disposed) {
        return;
      }
      this.callbacks.onProtocolError(
        error instanceof Error ? error.message : "Could not obtain a realtime ticket.",
      );
      this.callbacks.onStatus("retrying");
      this.scheduleRetry();
    }
  }

  private scheduleRetry(): void {
    this.clearRetryTimer();
    if (this.disposed) {
      return;
    }

    this.client = null;
    this.callbacks.onStatus("retrying");
    const delay = this.nextRetryDelayMs;
    this.nextRetryDelayMs = Math.min(this.nextRetryDelayMs * 2, this.maximumRetryDelayMs);
    this.retryTimer = window.setTimeout(() => {
      this.retryTimer = null;
      void this.connect();
    }, delay);
  }

  private clearRetryTimer(): void {
    if (this.retryTimer === null) {
      return;
    }
    window.clearTimeout(this.retryTimer);
    this.retryTimer = null;
  }
}
