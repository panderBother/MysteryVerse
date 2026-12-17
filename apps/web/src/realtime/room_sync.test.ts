import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { RealtimeClientCallbacks } from "./client";
import type { RealtimeSocketLike } from "./client";
import { RoomRealtimeSync } from "./room_sync";
import type { RealtimeStatus } from "./client";
import type { RealtimeTicket, RealtimeTicketRequest } from "./protocol";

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

  close(): void {
    this.closed = true;
    this.closeListeners.forEach((listener) => listener(new CloseEvent("close")));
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

function envelope(stream: string, seq: number, eventType = `room.event.${seq}`) {
  return {
    event_id: `event-${stream}-${seq}`,
    event_type: eventType,
    stream,
    stream_id: "room-1",
    seq,
    schema_version: 1,
    timestamp: "2026-12-11T00:00:00Z",
    payload: {},
  };
}

function ticket(count: number): RealtimeTicket {
  return {
    ticket: `ticket-${count}`,
    ws_url: `ws://realtime.test/${count}`,
    expires_at: "2026-12-11T01:00:00Z",
    connection_id_hint: `connection-${count}`,
  };
}

function createHarness() {
  const sockets: FakeWebSocket[] = [];
  let ticketCount = 0;
  const issueTicket = vi.fn((input: RealtimeTicketRequest) => {
    if (input.room_id.length === 0) {
      return Promise.reject(new Error("room_id is required."));
    }
    ticketCount += 1;
    return Promise.resolve(ticket(ticketCount));
  });
  const statuses: RealtimeStatus[] = [];
  const roomEvents: unknown[] = [];
  const chatMessages: unknown[] = [];
  const resyncs: string[] = [];
  const callbacks: RealtimeClientCallbacks = {
    onRoomSnapshot: vi.fn(),
    onChatSnapshot: vi.fn(),
    onRoomEvent: (event) => {
      roomEvents.push(event);
    },
    onChatMessage: (event) => {
      chatMessages.push(event);
    },
    onResync: (reason) => {
      resyncs.push(reason);
    },
    onProtocolError: vi.fn(),
    onStatus: (status) => {
      statuses.push(status);
    },
  };
  const sync = new RoomRealtimeSync({
    roomID: "room-1",
    getSequences: () => ({ room: 0, chat: 0 }),
    issueTicket,
    socketFactory: () => {
      const socket = new FakeWebSocket();
      sockets.push(socket);
      return socket;
    },
    callbacks,
  });
  return { sockets, issueTicket, statuses, roomEvents, chatMessages, resyncs, callbacks, sync };
}

async function openFirst(harness: ReturnType<typeof createHarness>): Promise<void> {
  harness.sync.start();
  await Promise.resolve();
  const socket = harness.sockets[0];
  if (!socket) {
    throw new Error("Expected a realtime socket.");
  }
  socket.emitOpen();
  socket.emit(envelope("system", 1, "server.ready"));
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("RoomRealtimeSync", () => {
  it("issues fresh tickets and subscribes after server.ready", async () => {
    const harness = createHarness();
    await openFirst(harness);

    expect(harness.issueTicket).toHaveBeenCalledTimes(1);
    expect(harness.issueTicket.mock.calls[0]?.[0]).toEqual({
      room_id: "room-1",
      last_room_seq: 0,
      protocol_version: "mvws.v1",
    });
    expect(harness.sockets[0]?.sent).toHaveLength(2);
    expect(harness.statuses).toContain("open");
  });

  it("accepts contiguous events, deduplicates, and requests a snapshot on a gap", async () => {
    const harness = createHarness();
    await openFirst(harness);
    const socket = harness.sockets[0] as FakeWebSocket;

    socket.emit(envelope("room", 1));
    socket.emit(envelope("room", 1));
    expect(harness.roomEvents).toHaveLength(1);

    socket.emit(envelope("room", 4));
    expect(harness.resyncs).toHaveLength(1);
    expect(socket.closed).toBe(false);
    expect(JSON.parse(socket.sent[3]!)).toEqual({
      event_type: "resync.request",
      schema_version: 1,
      payload: {
        room_id: "room-1",
        last_room_seq: 0,
        last_room_chat_seq: 0,
        reason: "room_seq_gap",
      },
    });

    socket.emit({
      ...envelope("room", 4, "room.snapshot"),
      payload: {
        projection: { room_event_seq: 4 },
        events: [],
        current_seq: 4,
        has_more: false,
      },
    });
    socket.emit({
      ...envelope("room_chat", 0, "room_chat.snapshot"),
      payload: {
        messages: [],
        current_chat_seq: 0,
        has_more: false,
      },
    });
    socket.emit(envelope("room", 5));
    expect(harness.roomEvents).toHaveLength(2);
    expect(harness.issueTicket).toHaveBeenCalledTimes(1);
    expect(harness.sockets).toHaveLength(1);
  });

  it("captures authoritative snapshots and detects chat gaps", async () => {
    const harness = createHarness();
    await openFirst(harness);
    const socket = harness.sockets[0] as FakeWebSocket;

    socket.emit({
      ...envelope("room", 10, "room.snapshot"),
      payload: {
        projection: { room_event_seq: 10 },
        events: [],
        current_seq: 10,
        has_more: false,
      },
    });
    socket.emit({
      ...envelope("room_chat", 2, "room_chat.snapshot"),
      payload: {
        messages: [],
        current_chat_seq: 2,
        has_more: false,
      },
    });
    expect(harness.callbacks.onRoomSnapshot).toHaveBeenCalledTimes(1);
    expect(harness.callbacks.onChatSnapshot).toHaveBeenCalledTimes(1);

    socket.emit({
      ...envelope("room_chat", 5, "room.message_received"),
      payload: {
        message_id: "message-5",
        event_id: "event-room_chat-5",
        sender: { user_id: "user-1", display_name: "Player" },
        text: "hello",
        chat_seq: 5,
        sent_at: "2026-12-11T00:00:00Z",
        moderation_status: "allowed",
      },
    });
    expect(harness.resyncs).toHaveLength(1);
  });

  it("stops retrying after dispose", async () => {
    const issueTicket = vi.fn(() => Promise.reject(new Error("ticket unavailable")));
    const statuses: RealtimeStatus[] = [];
    const sync = new RoomRealtimeSync({
      roomID: "room-1",
      getSequences: () => ({ room: 0, chat: 0 }),
      issueTicket,
      socketFactory: () => new FakeWebSocket(),
      callbacks: {
        onRoomSnapshot: vi.fn(),
        onChatSnapshot: vi.fn(),
        onRoomEvent: vi.fn(),
        onChatMessage: vi.fn(),
        onResync: vi.fn(),
        onProtocolError: vi.fn(),
        onStatus: (status) => {
          statuses.push(status);
        },
      },
    });

    sync.start();
    await Promise.resolve();
    expect(statuses).toContain("retrying");
    sync.dispose();
    await vi.advanceTimersByTimeAsync(20_000);
    expect(issueTicket).toHaveBeenCalledTimes(1);
  });
});
it("closes permanently after a session revocation", async () => {
  const harness = createHarness();
  await openFirst(harness);
  const socket = harness.sockets[0] as FakeWebSocket;

  socket.emit({
    ...envelope("system", 1, "session.revoked"),
    stream_id: "user-1",
    payload: { reason: "logout" },
  });

  expect(socket.closed).toBe(true);
  expect(harness.statuses).toContain("closed");
  await vi.advanceTimersByTimeAsync(20_000);
  expect(harness.issueTicket).toHaveBeenCalledTimes(1);
  expect(harness.sockets).toHaveLength(1);
});
it("acknowledges accepted room events once", async () => {
  const harness = createHarness();
  await openFirst(harness);
  const socket = harness.sockets[0] as FakeWebSocket;

  socket.emit(envelope("room", 1));
  socket.emit(envelope("room", 1));

  expect(harness.roomEvents).toHaveLength(1);
  expect(JSON.parse(socket.sent[2]!)).toEqual({
    event_type: "message.ack",
    schema_version: 1,
    payload: { event_id: "event-room-1" },
  });
  expect(socket.sent).toHaveLength(3);
});
