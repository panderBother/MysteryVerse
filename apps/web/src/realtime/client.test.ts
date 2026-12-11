import { describe, expect, it, vi } from "vitest";

import { RealtimeSocket, type RealtimeClientCallbacks } from "./client";
import type { RealtimeSocketLike } from "./client";

class FakeWebSocket implements RealtimeSocketLike {
  readonly sent: string[] = [];
  readonly openListeners: Array<(event: Event) => void> = [];
  readonly messageListeners: Array<(event: MessageEvent<string>) => void> = [];
  readonly closeListeners: Array<(event: CloseEvent) => void> = [];
  closed = false;

  addEventListener(
    type: "open" | "message" | "close" | "error",
    listener: (event: Event | MessageEvent<string> | CloseEvent) => void,
  ): void {
    if (type === "open") {
      this.openListeners.push(listener);
    } else if (type === "message") {
      this.messageListeners.push(listener);
    } else {
      this.closeListeners.push(listener);
    }
  }

  send(data: string): void {
    this.sent.push(data);
  }

  close(code?: number, reason?: string): void {
    this.closed = true;
    this.closeListeners.forEach((listener) =>
      listener(new CloseEvent("close", { code: code ?? 1000, reason: reason ?? "" })),
    );
  }

  emitOpen(): void {
    this.openListeners.forEach((listener) => listener(new Event("open")));
  }

  emit(value: unknown): void {
    this.messageListeners.forEach((listener) =>
      listener(new MessageEvent<string>("message", { data: JSON.stringify(value) })),
    );
  }
}

function envelope(eventType: string, stream: string, seq: number, payload: unknown) {
  return {
    event_id: `event-${seq}`,
    event_type: eventType,
    stream,
    stream_id: "room-1",
    seq,
    schema_version: 1,
    timestamp: "2026-12-11T00:00:00Z",
    payload,
  };
}

describe("RealtimeSocket", () => {
  it("waits for server.ready and sends both room subscriptions", () => {
    const socket = new FakeWebSocket();
    const callbacks: RealtimeClientCallbacks = {
      onRoomSnapshot: vi.fn(),
      onChatSnapshot: vi.fn(),
      onRoomEvent: vi.fn(),
      onChatMessage: vi.fn(),
      onResync: vi.fn(),
      onProtocolError: vi.fn(),
      onStatus: vi.fn(),
    };
    new RealtimeSocket({
      ticket: "ticket-1",
      wsURL: "ws://realtime.test/ws/v1",
      roomID: "room-1",
      lastRoomSeq: 7,
      lastChatSeq: 3,
      socketFactory: () => socket,
      callbacks,
    });

    socket.emitOpen();
    socket.emit(envelope("server.ready", "system", 1, { connection_id: "conn-1" }));
    expect(JSON.parse(socket.sent[0] ?? "{}")).toEqual({
      event_type: "room.subscribe",
      schema_version: 1,
      payload: { room_id: "room-1", last_room_seq: 7, protocol_version: "mvws.v1" },
    });
    expect(JSON.parse(socket.sent[1] ?? "{}")).toEqual({
      event_type: "room_chat.subscribe",
      schema_version: 1,
      payload: { room_id: "room-1", last_chat_seq: 3, protocol_version: "mvws.v1" },
    });
  });

  it("dispatches snapshots and rejects mismatched streams", () => {
    const socket = new FakeWebSocket();
    const onRoomSnapshot = vi.fn();
    const onChatSnapshot = vi.fn();
    const onProtocolError = vi.fn();
    const client = new RealtimeSocket({
      ticket: "ticket-1",
      wsURL: "ws://realtime.test/ws/v1",
      roomID: "room-1",
      lastRoomSeq: 0,
      lastChatSeq: 0,
      socketFactory: () => socket,
      callbacks: {
        onRoomSnapshot,
        onChatSnapshot,
        onRoomEvent: vi.fn(),
        onChatMessage: vi.fn(),
        onResync: vi.fn(),
        onProtocolError,
        onStatus: vi.fn(),
      },
    });

    socket.emit(envelope("server.ready", "system", 1, {}));
    socket.emit(
      envelope("room.snapshot", "room", 5, {
        projection: { room_event_seq: 5 },
        events: [],
        current_seq: 5,
        has_more: false,
      }),
    );
    socket.emit(
      envelope("room_chat.snapshot", "room_chat", 2, {
        messages: [],
        current_chat_seq: 2,
        has_more: false,
      }),
    );
    socket.emit(envelope("room.event", "game", 1, {}));

    expect(onRoomSnapshot).toHaveBeenCalledTimes(1);
    expect(onChatSnapshot).toHaveBeenCalledTimes(1);
    expect(onProtocolError).toHaveBeenCalledWith(
      "Realtime envelope is not supported by this room client.",
    );
    client.close();
    expect(socket.closed).toBe(true);
  });
});
