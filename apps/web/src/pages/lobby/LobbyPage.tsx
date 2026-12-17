import { useQuery } from "@tanstack/react-query";
import { DoorOpen, Users } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "react-router-dom";

import { useSessionQuery } from "../../features/auth/api";
import { listPublicRooms, type PublicRoomCard } from "../../features/room/api";
import { CreateRoomPanel } from "../../features/room/CreateRoomPanel";

export function LobbyPage(): React.JSX.Element {
  const navigate = useNavigate();
  const session = useSessionQuery();
  const rooms = useQuery({
    queryKey: ["rooms", "public"],
    queryFn: listPublicRooms,
    refetchInterval: 5_000,
  });
  const [roomCode, setRoomCode] = useState("");

  const normalizeRoomCode = roomCode.trim();

  return (
    <main className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:py-10">
      <section className="grid gap-8 border-b border-border-subtle pb-10 lg:grid-cols-[minmax(0,1fr)_360px] lg:items-end">
        <div>
          <p className="font-mono text-caption text-action">PLAYER LOBBY / READY</p>
          <h1 className="mt-3 font-narrative text-[clamp(2rem,5vw,4rem)] leading-tight">
            找到案件，召集玩家。
          </h1>
          <p className="mt-4 max-w-2xl text-body leading-7 text-content-secondary">
            先选择一个已发布剧本创建房间，再把邀请链接发给其他玩家。等待房使用快照 +
            增量同步，断开后自动恢复 REST 补偿。
          </p>
          <button
            className="mt-5 inline-flex min-h-11 items-center gap-2 rounded-control bg-action px-4 text-ui font-semibold text-action-ink"
            onClick={() => void navigate("/rooms/create")}
            type="button"
          >
            创建房间
          </button>
        </div>

        <form
          className="grid gap-3 border-l-2 border-border-strong pl-4"
          onSubmit={(event) => {
            event.preventDefault();
            if (normalizeRoomCode) {
              void navigate(`/rooms/${normalizeRoomCode}`);
            }
          }}
        >
          <label className="grid gap-2 text-ui">
            <span className="text-content-secondary">通过房间 ID 加入</span>
            <input
              className="min-h-11 rounded-control border border-border-strong bg-transparent px-3 font-mono text-ui outline-none focus:border-action"
              onChange={(event) => setRoomCode(event.target.value)}
              placeholder="输入 26 位房间 ULID"
              value={roomCode}
            />
          </label>
          <button
            className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control border border-border-strong px-4 text-ui font-semibold hover:border-action hover:text-action"
            type="submit"
          >
            <DoorOpen aria-hidden="true" className="size-4" />
            进入等待房
          </button>
        </form>
      </section>

      <CreateRoomPanel nickname={session.data?.profile.nickname} showHeading />

      <section className="mt-12 border-t border-border-subtle pt-8">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <p className="font-mono text-caption text-content-muted">OPEN ROOMS</p>
            <h2 className="mt-2 font-narrative text-h2">等待中的房间</h2>
          </div>
          <span className="inline-flex items-center gap-2 font-mono text-caption text-content-muted">
            <Users aria-hidden="true" className="size-4" />
            {rooms.data?.items.length ?? 0} ROOMS
          </span>
        </div>

        <div className="mt-5 grid gap-px overflow-hidden border border-border-subtle bg-border-subtle sm:grid-cols-2 lg:grid-cols-3">
          {rooms.data?.items.map((room: PublicRoomCard) => (
            <button
              className="flex min-h-28 flex-col justify-between bg-surface p-4 text-left hover:bg-surface-raised"
              key={room.room_id}
              onClick={() => void navigate(`/rooms/${room.room_id}`)}
              type="button"
            >
              <div>
                <p className="font-mono text-micro text-content-muted">
                  {room.status.toUpperCase()} / {room.visibility.toUpperCase()}
                </p>
                <p className="mt-2 font-ui text-ui font-semibold">{room.script_title}</p>
              </div>
              <div className="mt-4 flex items-center justify-between gap-3 text-ui text-content-secondary">
                <span className="truncate">房主 {room.host_public_name}</span>
                <span className="font-mono">
                  {room.players}/{room.capacity}
                </span>
              </div>
            </button>
          ))}
        </div>
        {rooms.data?.items.length === 0 ? (
          <p className="mt-5 text-ui text-content-muted">暂无公开等待房，创建一局后这里会出现。</p>
        ) : null}
      </section>
    </main>
  );
}
