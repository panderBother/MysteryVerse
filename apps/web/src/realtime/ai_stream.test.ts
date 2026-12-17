import { describe, expect, it } from "vitest";

import { AIStreamReducer } from "./ai_stream";
import type { RealtimeEnvelope } from "./protocol";

function envelope(eventID: string, runID: string, seq: number, payload: unknown): RealtimeEnvelope {
  return {
    event_id: eventID,
    event_type: "ai.stream.chunk",
    stream: "ai_stream",
    stream_id: runID,
    seq,
    schema_version: 1,
    game_id: "game-1",
    timestamp: "2026-12-17T00:00:00Z",
    payload,
  };
}

function chunk(
  eventID: string,
  seq: number,
  chunkIndex: number,
  overrides: Record<string, unknown> = {},
): RealtimeEnvelope {
  return envelope(eventID, "run-1", seq, {
    chunk_index: chunkIndex,
    text: `chunk-${chunkIndex}`,
    done: false,
    ...overrides,
  });
}

describe("AIStreamReducer", () => {
  it("applies ordered chunks and marks the stream done", () => {
    const reducer = new AIStreamReducer();
    const first = reducer.reduce("game-1", chunk("event-1", 1, 0));
    expect(first).toMatchObject({ nextChunkIndex: 1, text: "chunk-0", done: false });
    const final = reducer.reduce(
      "game-1",
      chunk("event-2", 2, 1, {
        done: true,
        text: "chunk-1",
        finish_reason: "stop",
      }),
    );
    expect(final).toMatchObject({
      nextChunkIndex: 2,
      text: "chunk-0chunk-1",
      done: true,
      finishReason: "stop",
    });
  });

  it("deduplicates an event id", () => {
    const reducer = new AIStreamReducer();
    const first = reducer.reduce("game-1", chunk("event-1", 1, 0));
    const duplicate = reducer.reduce("game-1", chunk("event-1", 1, 0));
    expect(first).not.toBeNull();
    expect(duplicate).toBeNull();
    expect(first?.chunks).toHaveLength(1);
  });

  it("buffers an out-of-order chunk and flushes once the gap is filled", () => {
    const reducer = new AIStreamReducer();
    const first = reducer.reduce("game-1", chunk("event-1", 1, 0));
    const third = reducer.reduce("game-1", chunk("event-3", 3, 2));
    expect(third).toBe(first);
    expect(third?.chunks).toHaveLength(1);
    expect(third?.nextChunkIndex).toBe(1);

    const second = reducer.reduce("game-1", chunk("event-2", 2, 1));
    expect(second).toBe(third);
    expect(second?.chunks.map((item) => item.chunkIndex)).toEqual([0, 1, 2]);
    expect(second?.text).toBe("chunk-0chunk-1chunk-2");
  });

  it("rejects another game identity", () => {
    const reducer = new AIStreamReducer();
    const rejected = reducer.reduce("game-2", chunk("event-1", 1, 0));
    expect(rejected).toBeNull();

    const accepted = reducer.reduce("game-1", chunk("event-2", 2, 0));
    expect(accepted?.chunks).toHaveLength(1);
  });

  it("rejects malformed payloads without poisoning event deduplication", () => {
    const reducer = new AIStreamReducer();
    expect(reducer.reduce("game-1", chunk("event-bad", 1, -1))).toBeNull();
    expect(reducer.reduce("game-1", chunk("event-good", 2, 0))).not.toBeNull();
  });

  it("does not treat a retained ai chunk gap as a game resync", () => {
    const reducer = new AIStreamReducer();
    const state = reducer.reduce("game-1", chunk("event-2", 2, 2));
    expect(state?.nextChunkIndex).toBe(0);
    expect(state?.chunks).toHaveLength(0);
    expect(state?.text).toBe("");
  });
});
