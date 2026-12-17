import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { GameRealtimeCallbacks } from "./game_client";
import type { RealtimeStatus } from "./client";
import type { RealtimeSocketLike } from "./client";
import { GameRealtimeSync } from "./game_sync";
import type { GameSnapshotPayload, RealtimeTicket, RealtimeTicketRequest } from "./protocol";

class FakeWebSocket implements RealtimeSocketLike {
  readonly sent: string[] = [];
  readonly messageListeners: Array<(event: MessageEvent<string>) => void> = [];
  readonly closeListeners: Array<(event: CloseEvent) => void> = [];
  closed = false;

  addEventListener(
    type: "open" | "close" | "error" | "message",
    listener: (event: Event | CloseEvent | MessageEvent<string>) => void,
  ): void {
    if (type === "message") {
      this.messageListeners.push(listener);
    } else if (type === "close") {
      this.closeListeners.push(listener);
    }
  }

  send(data: string): void {
    this.sent.push(data);
  }

  close(): void {
    if (this.closed) {
      return;
    }
    this.closed = true;
    this.closeListeners.forEach((listener) => listener(new CloseEvent("close")));
  }

  emit(value: unknown): void {
    this.messageListeners.forEach((listener) =>
      listener(new MessageEvent<string>("message", { data: JSON.stringify(value) })),
    );
  }
}

function envelope(seq: number): Record<string, unknown> {
  return {
    event_id: `event-${seq}`,
    event_type: `game.event.${seq}`,
    stream: "game",
    stream_id: "game-1",
    seq,
    schema_version: 1,
    game_id: "game-1",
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

function snapshotPayload(currentSeq = 12): GameSnapshotPayload {
  return {
    projection: {
      game_id: "game-1",
      room_id: "room-1",
      game_type: "script_murder",
      status: "running",
      state_version: 3,
      event_seq: currentSeq,
      viewer: { player_id: "player-1", role_id: "role-1" },
      phase: {
        key: "phase-1",
        type: "read",
        title: "阅读",
        started_at: "2026-12-11T00:00:00Z",
        deadline_at: null,
        paused: false,
      },
      players: [],
      public_state: {},
      private_state: {},
      available_actions: [],
      viewer_capabilities: [],
    },
    events: [],
    current_seq: currentSeq,
    state_version: 3,
    has_more: false,
    requires_snapshot: false,
  };
}

function createHarness() {
  const sockets: FakeWebSocket[] = [];
  let ticketCount = 0;
  const issueTicket = vi.fn((input: RealtimeTicketRequest) => {
    if (input.game_id !== "game-1" || input.room_id !== "room-1") {
      throw new Error("The game ticket request is invalid.");
    }
    ticketCount += 1;
    return Promise.resolve(ticket(ticketCount));
  });
  const statuses: RealtimeStatus[] = [];
  const snapshots: GameSnapshotPayload[] = [];
  const events: unknown[] = [];
  const resyncs: string[] = [];
  const callbacks: GameRealtimeCallbacks = {
    onSnapshot: (payload) => {
      snapshots.push(payload);
    },
    onEvent: (event) => {
      events.push(event);
    },
    onResync: (reason) => {
      resyncs.push(reason);
    },
    onProtocolError: (message) => {
      console.log("protocol error", message);
    },
    onStatus: (status) => {
      statuses.push(status);
    },
  };
  const sync = new GameRealtimeSync({
    gameID: "game-1",
    roomID: "room-1",
    getSequence: () => ({ seq: 0, stateVersion: 0 }),
    issueTicket,
    socketFactory: () => {
      const socket = new FakeWebSocket();
      sockets.push(socket);
      return socket;
    },
    callbacks,
  });
  return { sockets, issueTicket, statuses, snapshots, events, resyncs, callbacks, sync };
}

async function openFirst(harness: ReturnType<typeof createHarness>): Promise<void> {
  harness.sync.start();
  await Promise.resolve();
  const socket = harness.sockets[0];
  if (!socket) {
    throw new Error("Expected a game realtime socket.");
  }
  socket.emit({
    event_id: "ready-1",
    event_type: "server.ready",
    stream: "system",
    stream_id: "system",
    seq: 1,
    schema_version: 1,
    timestamp: "2026-12-11T00:00:00Z",
    payload: {},
  });
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

describe("GameRealtimeSync", () => {
  it("issues a fresh ticket and subscribes from the last game sequence", async () => {
    const harness = createHarness();
    await openFirst(harness);

    expect(harness.issueTicket).toHaveBeenCalledTimes(1);
    expect(harness.issueTicket.mock.calls[0]?.[0]).toEqual({
      room_id: "room-1",
      game_id: "game-1",
      last_game_seq: 0,
      protocol_version: "mvws.v1",
    });
    expect(harness.sockets[0]?.sent).toHaveLength(1);
    expect(JSON.parse(harness.sockets[0]!.sent[0]!)).toEqual({
      event_type: "game.subscribe",
      schema_version: 1,
      payload: {
        game_id: "game-1",
        last_game_seq: 0,
        last_state_version: 0,
        protocol_version: "mvws.v1",
      },
    });
    expect(harness.statuses).toContain("open");
  });

  it("sends an application heartbeat and ignores the server pong", async () => {
    const harness = createHarness();
    await openFirst(harness);
    const socket = harness.sockets[0]!;

    await vi.advanceTimersByTimeAsync(20_000);
    expect(JSON.parse(socket.sent[1]!)).toEqual({
      event_type: "heartbeat.ping",
      schema_version: 1,
      payload: {},
    });

    socket.emit({
      event_id: "pong-1",
      event_type: "heartbeat.pong",
      stream: "system",
      stream_id: "system",
      seq: 2,
      schema_version: 1,
      timestamp: "2026-12-11T00:00:00Z",
      payload: { server_time: "2026-12-11T00:00:20Z", room_seq: 0, game_seq: 12 },
    });
    expect(harness.events).toHaveLength(0);
  });

  it("accepts a viewer-scoped snapshot and deduplicates events", async () => {
    const harness = createHarness();
    await openFirst(harness);
    const socket = harness.sockets[0]!;
    socket.emit({
      ...envelope(10),
      event_type: "game.snapshot",
      payload: snapshotPayload(10),
    });
    socket.emit(envelope(11));
    socket.emit(envelope(11));

    expect(harness.snapshots).toHaveLength(1);
    expect(harness.events).toHaveLength(1);
    expect(harness.resyncs).toHaveLength(0);
  });

  it("requests an authoritative snapshot after an event gap", async () => {
    const harness = createHarness();
    await openFirst(harness);
    const socket = harness.sockets[0]!;

    socket.emit(envelope(1));
    socket.emit(envelope(4));
    expect(harness.resyncs).toHaveLength(1);
    expect(socket.closed).toBe(false);
    expect(JSON.parse(socket.sent[2]!)).toEqual({
      event_type: "resync.request",
      schema_version: 1,
      payload: {
        game_id: "game-1",
        last_game_seq: 0,
        last_state_version: 0,
        reason: "game_seq_gap",
      },
    });

    socket.emit({
      ...envelope(4),
      event_type: "game.snapshot",
      payload: snapshotPayload(4),
    });
    socket.emit(envelope(5));
    expect(harness.snapshots).toHaveLength(1);
    expect(harness.events).toHaveLength(2);
    expect(harness.issueTicket).toHaveBeenCalledTimes(1);
    expect(harness.sockets).toHaveLength(1);
  });

  it("stops ticket retry after dispose", async () => {
    const issueTicket = vi.fn(() => Promise.reject(new Error("ticket unavailable")));
    const statuses: RealtimeStatus[] = [];
    const sync = new GameRealtimeSync({
      gameID: "game-1",
      roomID: "room-1",
      getSequence: () => ({ seq: 0, stateVersion: 0 }),
      issueTicket,
      socketFactory: () => new FakeWebSocket(),
      callbacks: {
        onSnapshot: vi.fn(),
        onEvent: vi.fn(),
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
  const socket = harness.sockets[0]!;

  socket.emit({
    event_id: "revoked-1",
    event_type: "session.revoked",
    stream: "system",
    stream_id: "user-1",
    seq: 1,
    schema_version: 1,
    timestamp: "2026-12-11T00:00:00Z",
    payload: { reason: "logout" },
  });

  expect(socket.closed).toBe(true);
  expect(harness.statuses).toContain("closed");
  await vi.advanceTimersByTimeAsync(20_000);
  expect(harness.issueTicket).toHaveBeenCalledTimes(1);
  expect(harness.sockets).toHaveLength(1);
});
it("acknowledges accepted game events once", async () => {
  const harness = createHarness();
  await openFirst(harness);
  const socket = harness.sockets[0]!;

  socket.emit(envelope(1));
  socket.emit(envelope(1));

  expect(harness.events).toHaveLength(1);
  expect(JSON.parse(socket.sent[1]!)).toEqual({
    event_type: "message.ack",
    schema_version: 1,
    payload: { event_id: "event-1" },
  });
  expect(socket.sent).toHaveLength(2);
});
