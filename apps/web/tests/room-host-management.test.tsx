import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { RoomProjection } from "../src/generated/contracts";
import { SESSION_QUERY_KEY } from "../src/features/auth/api";
import { RoomPage } from "../src/pages/room/RoomPage";

const api = vi.hoisted(() => ({
  applyRoomHostAction: vi.fn(),
  createRoomInvitation: vi.fn(),
  revokeRoomInvitations: vi.fn(),
  getRoomProjection: vi.fn(),
  joinRoom: vi.fn(),
  leaveRoom: vi.fn(),
  listRoomEvents: vi.fn(),
  listRoomMessages: vi.fn(),
  sendRoomMessage: vi.fn(),
  setRoomReady: vi.fn(),
  startRoomGame: vi.fn(),
}));

vi.mock("../src/features/room/api", () => api);
vi.mock("../src/features/invitation/api", () => api);

const projection: RoomProjection = {
  room: {
    id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
    game_type: "script_murder",
    script_version_id: "01M8GQGJA128VTV6YANV7T3D75",
    title: "Host Management Room",
    host_user_id: "host-user",
    visibility: "public",
    has_password: false,
    capacity: { min: 2, max: 3 },
    status: "waiting",
    room_event_seq: 5,
    expires_at: null,
    row_version: 1,
  },
  members: [
    {
      id: "member-host",
      user_id: "host-user",
      public_no: "MVHOST",
      nickname: "Host",
      avatar_url: null,
      seat_no: 1,
      room_role: "host",
      member_status: "joined",
      ready_at: null,
      joined_at: "2026-11-28T00:00:00Z",
    },
    {
      id: "member-player",
      user_id: "player-user",
      public_no: "MVPLAYER",
      nickname: "Player",
      avatar_url: null,
      seat_no: 2,
      room_role: "player",
      member_status: "ready",
      ready_at: "2026-11-28T00:01:00Z",
      joined_at: "2026-11-28T00:00:30Z",
    },
  ],
  viewer_capabilities: ["close_room", "transfer_host", "kick", "ready", "leave_room"],
  room_event_seq: 5,
  can_start: false,
};

function renderRoomPage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  queryClient.setQueryData(SESSION_QUERY_KEY, {
    user: { id: "host-user", public_no: "MVHOST", status: "active" },
    profile: {
      nickname: "Host",
      avatar_url: null,
      bio: null,
      locale: "zh-CN",
      timezone: "Asia/Shanghai",
      moderation_status: "approved",
      row_version: 1,
    },
    privacy: {
      history_visibility: "private",
      online_visibility: "friends",
      profile_visibility: "public",
      friend_request_policy: "friends_of_friends",
    },
    statistics: {
      games_started: 0,
      games_completed: 0,
      games_won: 0,
      script_murder_games: 0,
      werewolf_games: 0,
      rpg_games: 0,
      experience: 0,
      level: 1,
    },
    capabilities: [],
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/rooms/room-id"]}>
        <Routes>
          <Route element={<RoomPage />} path="/rooms/:roomId" />
          <Route element={<p>Lobby</p>} path="/" />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("RoomPage host management", () => {
  beforeEach(() => {
    api.getRoomProjection.mockResolvedValue(projection);
    api.listRoomMessages.mockResolvedValue({ items: [], next_cursor: null });
    api.listRoomEvents.mockResolvedValue({ events: [], current_seq: 5, has_more: false });
    api.applyRoomHostAction.mockResolvedValue({
      accepted_action: "close",
      room_status: "cancelled",
      room_event_seq: 6,
      requires_confirmation: false,
    });
  });

  it("confirms and submits the close room host action", async () => {
    const user = userEvent.setup();
    renderRoomPage();

    expect(await screen.findByRole("heading", { name: "房间成员" })).toBeVisible();
    await user.click(screen.getByRole("button", { name: "关闭房间" }));
    expect(screen.getByRole("heading", { name: "关闭房间" })).toBeVisible();
    await user.click(screen.getByRole("button", { name: "确认" }));

    await waitFor(() => {
      expect(api.applyRoomHostAction).toHaveBeenCalledWith("room-id", {
        action: "close",
        reason: "host_close",
        expected_room_event_seq: 5,
      });
    });
  });

  it("creates, copies, and revokes a host invitation", async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    api.createRoomInvitation.mockResolvedValue({
      invitation_token: "invitation-token",
      share_url: "/invite/invitation-token",
      expires_at: "2026-12-04T01:00:00.000Z",
      max_uses: 10,
    });
    api.revokeRoomInvitations.mockResolvedValue({
      revoked_count: 1,
      room_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
    });
    renderRoomPage();

    expect(await screen.findByRole("button", { name: "生成邀请链接" })).toBeVisible();
    await user.click(screen.getByRole("button", { name: "生成邀请链接" }));

    expect(api.createRoomInvitation).toHaveBeenCalledWith("room-id");
    expect(await screen.findByRole("button", { name: "复制邀请链接" })).toBeVisible();

    await user.click(screen.getByRole("button", { name: "复制邀请链接" }));
    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/invite/invitation-token`);
    });

    await user.click(screen.getByRole("button", { name: "撤销当前邀请" }));
    await waitFor(() => {
      expect(api.revokeRoomInvitations).toHaveBeenCalledWith("room-id");
    });
    expect(await screen.findByRole("button", { name: "生成邀请链接" })).toBeVisible();
  });

  it("hides host invitation controls from non-host players", async () => {
    api.getRoomProjection.mockResolvedValue({
      ...projection,
      room: { ...projection.room, host_user_id: "actual-host" },
      members: projection.members.map((member) => ({
        ...member,
        room_role: member.user_id === "host-user" ? "player" : member.room_role,
      })),
      viewer_capabilities: ["ready", "leave_room"],
    });
    renderRoomPage();

    expect(await screen.findByRole("heading", { name: "房间成员" })).toBeVisible();
    expect(screen.queryByRole("button", { name: "生成邀请链接" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "撤销当前邀请" })).not.toBeInTheDocument();
  });
});
