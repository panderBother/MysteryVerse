import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState, type RefObject } from "react";

import type { RoomEventPage, RoomMessagePage } from "../features/room/api";
import type { RoomProjection } from "../generated/contracts";
import { RoomRealtimeSync } from "./room_sync";
import type { RealtimeStatus } from "./client";

interface RoomRealtimeOptions {
  roomID: string;
  enabled: boolean;
  statusRef: RefObject<RealtimeStatus>;
}

export interface RoomRealtimeState {
  status: RealtimeStatus;
  statusRef: RefObject<RealtimeStatus>;
}

export function useRoomRealtime({
  roomID,
  enabled,
  statusRef,
}: RoomRealtimeOptions): RoomRealtimeState {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<RealtimeStatus>("idle");
  const syncRef = useRef<RoomRealtimeSync | null>(null);

  useEffect(() => {
    if (!enabled || roomID.length === 0) {
      statusRef.current = "idle";
      return;
    }

    const projection = queryClient.getQueryData<RoomProjection>(["room", roomID]);
    const messages = queryClient.getQueryData<RoomMessagePage>(["room", roomID, "messages"]);
    const lastChatSeq =
      messages?.items.reduce((maximum, message) => Math.max(maximum, message.chat_seq), 0) ?? 0;

    const sync = new RoomRealtimeSync({
      roomID,
      getSequences: () => ({
        room:
          queryClient.getQueryData<RoomProjection>(["room", roomID])?.room_event_seq ??
          projection?.room_event_seq ??
          0,
        chat:
          queryClient
            .getQueryData<RoomMessagePage>(["room", roomID, "messages"])
            ?.items.reduce((maximum, message) => Math.max(maximum, message.chat_seq), 0) ??
          lastChatSeq,
      }),
      callbacks: {
        onRoomSnapshot: (payload) => {
          queryClient.setQueryData<RoomProjection>(["room", roomID], payload.projection);
          const currentEvents = queryClient.getQueryData<RoomEventPage>(["room", roomID, "events"]);
          queryClient.setQueryData<RoomEventPage>(
            ["room", roomID, "events"],
            mergeRoomEvents(currentEvents, payload.events, payload.current_seq, payload.has_more),
          );
          if (payload.has_more) {
            void queryClient.invalidateQueries({ queryKey: ["room", roomID, "events"] });
          }
        },
        onChatSnapshot: (payload) => {
          const currentMessages = queryClient.getQueryData<RoomMessagePage>([
            "room",
            roomID,
            "messages",
          ]);
          queryClient.setQueryData<RoomMessagePage>(
            ["room", roomID, "messages"],
            mergeRoomMessages(currentMessages, payload.messages),
          );
          if (payload.has_more) {
            void queryClient.invalidateQueries({ queryKey: ["room", roomID, "messages"] });
          }
        },
        onRoomEvent: () => {
          void queryClient.invalidateQueries({ queryKey: ["room", roomID] });
        },
        onChatMessage: () => {
          void queryClient.invalidateQueries({ queryKey: ["room", roomID, "messages"] });
        },
        onResync: () => {
          void queryClient.invalidateQueries({ queryKey: ["room", roomID] });
        },
        onProtocolError: () => {
          // The client remains responsible for reconnecting. Error rendering
          // continues to use REST query state, which remains authoritative.
        },
        onStatus: (nextStatus) => {
          statusRef.current = nextStatus;
          setStatus(nextStatus);
        },
      },
    });

    syncRef.current = sync;
    sync.start();

    return () => {
      syncRef.current = null;
      sync.dispose();
    };
  }, [enabled, queryClient, roomID, statusRef]);

  return { status, statusRef };
}

type RoomEventSnapshotItem = RoomEventPage["events"][number];

function mergeRoomEvents(
  current: RoomEventPage | undefined,
  incoming: readonly RoomEventSnapshotItem[],
  currentSeq: number,
  snapshotHasMore: boolean,
): RoomEventPage {
  const eventByID = new Map<string, RoomEventSnapshotItem>();
  for (const event of current?.events ?? []) {
    eventByID.set(event.event_id, event);
  }
  for (const event of incoming) {
    eventByID.set(event.event_id, event);
  }

  return {
    events: [...eventByID.values()].sort((left, right) => left.seq - right.seq),
    current_seq: Math.max(current?.current_seq ?? 0, currentSeq),
    has_more: snapshotHasMore || (current?.has_more ?? false),
  };
}

function mergeRoomMessages(
  current: RoomMessagePage | undefined,
  incoming: readonly RoomMessagePage["items"][number][],
): RoomMessagePage {
  const messageByID = new Map<string, RoomMessagePage["items"][number]>();
  for (const message of current?.items ?? []) {
    messageByID.set(message.message_id, message);
  }
  for (const message of incoming) {
    messageByID.set(message.message_id, message);
  }

  return {
    items: [...messageByID.values()].sort((left, right) => left.chat_seq - right.chat_seq),
    next_cursor: current?.next_cursor ?? null,
  };
}
