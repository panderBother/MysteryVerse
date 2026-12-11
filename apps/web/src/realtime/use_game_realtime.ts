import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import type { RefObject } from "react";

import type { GameProjection } from "../features/game/api";
import { GameRealtimeSync } from "./game_sync";
import type { GameSnapshotPayload } from "./protocol";
import type { RealtimeStatus } from "./client";

interface GameRealtimeOptions {
  gameID: string;
  roomID: string | undefined;
  enabled: boolean;
  statusRef: RefObject<RealtimeStatus>;
}

interface GameRealtimeState {
  status: RealtimeStatus;
  statusRef: RefObject<RealtimeStatus>;
}

export function useGameRealtime({
  gameID,
  roomID,
  enabled,
  statusRef,
}: GameRealtimeOptions): GameRealtimeState {
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<RealtimeStatus>("idle");
  const syncRef = useRef<GameRealtimeSync | null>(null);

  useEffect(() => {
    if (!enabled || roomID === undefined || roomID.length === 0) {
      statusRef.current = "idle";
      return;
    }

    const projection = queryClient.getQueryData<GameProjection>(["game", gameID, "projection"]);
    const lastSeq = projection?.event_seq ?? 0;
    const lastStateVersion = projection?.state_version ?? 0;

    const sync = new GameRealtimeSync({
      gameID,
      roomID,
      getSequence: () => ({
        seq:
          queryClient.getQueryData<GameProjection>(["game", gameID, "projection"])?.event_seq ??
          lastSeq,
        stateVersion:
          queryClient.getQueryData<GameProjection>(["game", gameID, "projection"])?.state_version ??
          lastStateVersion,
      }),
      callbacks: {
        onSnapshot: (payload: GameSnapshotPayload) => {
          queryClient.setQueryData<GameProjection>(
            ["game", gameID, "projection"],
            payload.projection,
          );
          void queryClient.invalidateQueries({ queryKey: ["game", gameID] });
        },
        onEvent: () => {
          void queryClient.invalidateQueries({ queryKey: ["game", gameID] });
        },
        onResync: () => {
          void queryClient.invalidateQueries({ queryKey: ["game", gameID] });
        },
        onProtocolError: () => {
          // REST query state remains authoritative while the sync reconnects.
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
  }, [enabled, gameID, queryClient, roomID, statusRef]);

  return { status, statusRef };
}
