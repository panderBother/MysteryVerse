import { issueRealtimeTicket, type RealtimeSocketFactory } from "./client";
import { GameRealtimeSocket, type GameRealtimeCallbacks } from "./game_client";
import type { AIStreamChunkPayload, RealtimeEnvelope } from "./protocol";
import { EventSequencer } from "./sequencer";

interface GameRealtimeSyncOptions {
  gameID: string;
  roomID: string;
  getSequence: () => { seq: number; stateVersion: number };
  issueTicket?: typeof issueRealtimeTicket;
  socketFactory?: RealtimeSocketFactory;
  aiRunID?: string;
  getAISequence?: () => number;
  initialRetryDelayMs?: number;
  maximumRetryDelayMs?: number;
  callbacks: GameRealtimeCallbacks & {
    onAIStream?: (envelope: RealtimeEnvelope, payload: AIStreamChunkPayload) => void;
  };
}

/**
 * Owns a game connection lifecycle. Each reconnect obtains a fresh ticket and
 * subscribes from the last REST-observed sequence. REST remains authoritative.
 */
export class GameRealtimeSync {
  private readonly gameID: string;
  private readonly roomID: string;
  private readonly getSequence: () => { seq: number; stateVersion: number };
  private readonly issueTicket: typeof issueRealtimeTicket;
  private readonly socketFactory: RealtimeSocketFactory | undefined;
  private readonly aiRunID: string | undefined;
  private readonly getAISequence: (() => number) | undefined;
  private readonly callbacks: GameRealtimeCallbacks;
  private readonly aiSequencer = new EventSequencer();
  private readonly initialRetryDelayMs: number;
  private readonly maximumRetryDelayMs: number;
  private readonly sequencer = new EventSequencer();
  private client: GameRealtimeSocket | null = null;
  private retryTimer: number | null = null;
  private nextRetryDelayMs: number;
  private disposed = false;
  private started = false;
  private resyncPending = false;

  constructor(options: GameRealtimeSyncOptions) {
    if (options.gameID.length === 0 || options.roomID.length === 0) {
      throw new Error("gameID and roomID are required.");
    }
    if (options.initialRetryDelayMs !== undefined && options.initialRetryDelayMs <= 0) {
      throw new Error("initialRetryDelayMs must be positive.");
    }
    if (options.maximumRetryDelayMs !== undefined && options.maximumRetryDelayMs <= 0) {
      throw new Error("maximumRetryDelayMs must be positive.");
    }

    this.gameID = options.gameID;
    this.aiRunID = options.aiRunID;
    this.getAISequence = options.getAISequence;
    this.roomID = options.roomID;
    this.getSequence = options.getSequence;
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

    const sequence = this.getSequence();
    this.sequencer.reset(sequence.seq);
    try {
      const ticket = await this.issueTicket({
        room_id: this.roomID,
        game_id: this.gameID,
        ...(this.aiRunID !== undefined ? { ai_run_id: this.aiRunID } : {}),
        last_game_seq: sequence.seq,
        protocol_version: "mvws.v1",
      });
      if (this.disposed) {
        return;
      }

      this.client = new GameRealtimeSocket({
        ticket: ticket.ticket,
        wsURL: ticket.ws_url,
        gameID: this.gameID,
        lastGameSeq: sequence.seq,
        lastStateVersion: sequence.stateVersion,
        ...(this.aiRunID !== undefined ? { aiRunID: this.aiRunID } : {}),
        ...(this.socketFactory ? { socketFactory: this.socketFactory } : {}),
        callbacks: {
          onSnapshot: (payload) => {
            this.resyncPending = false;
            this.sequencer.reset(payload.current_seq);
            this.callbacks.onSnapshot(payload);
          },
          onAIStream: (envelope, payload) => {
            if (this.getAISequence === undefined) {
              this.callbacks.onAIStream?.(envelope, payload);
              return;
            }
            const result = this.aiSequencer.accept(envelope.seq, envelope.event_id);
            if (result === "duplicate") {
              return;
            }
            if (result === "accepted" || result === "gap") {
              this.callbacks.onAIStream?.(envelope, payload);
              this.client?.requestMessageAck(envelope.event_id);
            }
          },
          onEvent: (envelope) => {
            const result = this.sequencer.accept(envelope.seq, envelope.event_id);
            if (result === "gap") {
              this.callbacks.onResync(`Game event gap detected at ${envelope.seq}.`);
              if (!this.resyncPending) {
                this.resyncPending = true;
                const sequence = this.getSequence();
                if (
                  !this.client?.requestResync({
                    game_id: this.gameID,
                    last_game_seq: sequence.seq,
                    last_state_version: sequence.stateVersion,
                    reason: "game_seq_gap",
                  })
                ) {
                  this.client?.close();
                }
              }
              return;
            }
            if (result === "accepted") {
              this.callbacks.onEvent(envelope);
              this.client?.requestMessageAck(envelope.event_id);
            }
          },
          onResync: this.callbacks.onResync,
          onSessionRevoked: () => {
            this.disposed = true;
            this.clearRetryTimer();
            this.client = null;
          },
          onProtocolError: this.callbacks.onProtocolError,
          onStatus: (status) => {
            if (status === "open") {
              this.nextRetryDelayMs = this.initialRetryDelayMs;
            }
            if (status === "closed") {
              this.resyncPending = false;
            }
            this.callbacks.onStatus(this.started ? status : "idle");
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
        error instanceof Error ? error.message : "Could not obtain a game realtime ticket.",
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
