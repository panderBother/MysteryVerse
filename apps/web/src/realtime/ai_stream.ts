import type { AIStreamChunkPayload, RealtimeEnvelope } from "./protocol";

export interface AIStreamChunk {
  eventID: string;
  seq: number;
  chunkIndex: number;
  text: string;
  done: boolean;
  finishReason?: "stop" | "length" | "error" | "cancelled";
}

export interface AIStreamState {
  runID: string;
  chunks: AIStreamChunk[];
  text: string;
  nextChunkIndex: number;
  done: boolean;
  finishReason?: "stop" | "length" | "error" | "cancelled";
}

interface PendingChunk {
  chunk: AIStreamChunk;
  payload: AIStreamChunkPayload;
}

function isChunkPayload(value: unknown): value is AIStreamChunkPayload {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const payload = value as Record<string, unknown>;
  const finishReason = payload["finish_reason"];
  return (
    typeof payload["chunk_index"] === "number" &&
    Number.isInteger(payload["chunk_index"]) &&
    payload["chunk_index"] >= 0 &&
    typeof payload["done"] === "boolean" &&
    (payload["text"] === undefined || typeof payload["text"] === "string") &&
    (finishReason === undefined ||
      finishReason === "stop" ||
      finishReason === "length" ||
      finishReason === "error" ||
      finishReason === "cancelled")
  );
}

/**
 * Buffers one run's temporary chunks locally. AI chunks are not authoritative,
 * so gaps are held rather than resynced, and the final official message still
 * comes from REST/game events.
 */
export class AIStreamReducer {
  private readonly eventIDs = new Set<string>();
  private readonly states = new Map<string, AIStreamState>();
  private readonly pending = new Map<string, PendingChunk[]>();

  reduce(gameID: string, envelope: RealtimeEnvelope): AIStreamState | null {
    if (
      envelope.stream !== "ai_stream" ||
      envelope.event_type !== "ai.stream.chunk" ||
      envelope.game_id !== gameID ||
      !isChunkPayload(envelope.payload) ||
      this.eventIDs.has(envelope.event_id)
    ) {
      return null;
    }
    this.eventIDs.add(envelope.event_id);
    const runID = envelope.stream_id;
    const state = this.state(runID);
    const chunk: AIStreamChunk = {
      eventID: envelope.event_id,
      seq: envelope.seq,
      chunkIndex: envelope.payload.chunk_index,
      text: envelope.payload.text ?? "",
      done: envelope.payload.done,
      ...(envelope.payload.finish_reason !== undefined
        ? { finishReason: envelope.payload.finish_reason }
        : {}),
    };
    if (chunk.chunkIndex < state.nextChunkIndex) {
      return state;
    }
    if (chunk.chunkIndex > state.nextChunkIndex) {
      const queue = this.pending.get(runID) ?? [];
      queue.push({ chunk, payload: envelope.payload });
      this.pending.set(runID, queue);
      return state;
    }
    this.apply(state, chunk);
    const queue = this.pending.get(runID) ?? [];
    while (queue.length > 0) {
      const nextIndex = state.nextChunkIndex;
      const foundIndex = queue.findIndex((item) => item.chunk.chunkIndex === nextIndex);
      if (foundIndex < 0) {
        break;
      }
      const item = queue.splice(foundIndex, 1)[0];
      if (item === undefined) {
        break;
      }
      this.apply(state, item.chunk);
    }
    if (queue.length === 0) {
      this.pending.delete(runID);
    }
    return state;
  }

  reset(runID?: string): void {
    if (runID === undefined) {
      this.eventIDs.clear();
      this.states.clear();
      this.pending.clear();
      return;
    }
    this.eventIDs.clear();
    this.states.delete(runID);
    this.pending.delete(runID);
  }

  private state(runID: string): AIStreamState {
    const existing = this.states.get(runID);
    if (existing !== undefined) {
      return existing;
    }
    const created: AIStreamState = {
      runID,
      chunks: [],
      text: "",
      nextChunkIndex: 0,
      done: false,
    };
    this.states.set(runID, created);
    return created;
  }

  private apply(state: AIStreamState, chunk: AIStreamChunk): void {
    state.chunks.push(chunk);
    state.text += chunk.text;
    state.nextChunkIndex = chunk.chunkIndex + 1;
    if (chunk.done) {
      state.done = true;
      if (chunk.finishReason !== undefined) {
        state.finishReason = chunk.finishReason;
      }
    }
  }
}
