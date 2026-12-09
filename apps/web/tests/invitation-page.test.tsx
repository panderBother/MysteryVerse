import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { waitFor } from "@testing-library/react";

import type { InvitationResolveResponse, RoomJoinResponse } from "../src/generated/contracts";
import { AppError } from "../src/lib/errors";
import { InvitePage } from "../src/pages/invite/InvitePage";

const api = vi.hoisted(() => ({
  isAuthenticationRequired: vi.fn(),
  useSessionQuery: vi.fn(),
  resolveInvitation: vi.fn(),
  joinRoom: vi.fn(),
}));

vi.mock("../src/features/auth/api", () => api);
vi.mock("../src/features/invitation/api", () => api);
vi.mock("../src/features/room/api", () => api);

const TOKEN = "invitation-id_hmac-token";
const ROOM_ID = "01M8GQGJ9N7M5FJ5KDQEMEPBE8";

function invitation(overrides: Partial<InvitationResolveResponse> = {}): InvitationResolveResponse {
  return {
    room_id: ROOM_ID,
    room_title: "Invitation Room",
    game_type: "script_murder",
    script_title: "Script",
    room_status: "waiting",
    player_count: 1,
    capacity: { min: 2, max: 3 },
    requires_login: false,
    requires_password: false,
    joinable: true,
    expires_at: "2026-12-04T00:00:00Z",
    ...overrides,
  };
}

function LoginCapture(): React.JSX.Element {
  const location = useLocation();
  return <p>Login {JSON.stringify(location.state)}</p>;
}

function renderInvitePage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[`/invite/${TOKEN}`]}>
        <Routes>
          <Route element={<InvitePage />} path="/invite/:token" />
          <Route element={<LoginCapture />} path="/login" />
          <Route element={<p>Room Joined</p>} path="/rooms/:roomId" />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function authError(code: string): AppError {
  return new AppError({ code, message: "Request failed.", retryable: false });
}

describe("InvitePage", () => {
  beforeEach(() => {
    api.useSessionQuery.mockReturnValue({
      data: { user: { id: "player-user" } },
      isError: false,
    });
    api.isAuthenticationRequired.mockImplementation(
      (error: unknown) => error instanceof AppError && error.code === "AUTH_REQUIRED",
    );
  });

  it("shows minimal room details and joins an open invitation", async () => {
    api.resolveInvitation.mockResolvedValue(invitation());
    api.joinRoom.mockResolvedValue({
      member: {
        id: "member-id",
        user_id: "player-user",
        public_no: "MVPLAYER",
        nickname: "Player",
        avatar_url: null,
        seat_no: 2,
        room_role: "player",
        member_status: "joined",
        ready_at: null,
        joined_at: "2026-12-04T00:00:00Z",
      },
      room_projection: {
        id: ROOM_ID,
        game_type: "script_murder",
        script_version_id: "01M8GQGJA128VTV6YANV7T3D75",
        title: "Invitation Room",
        host_user_id: "host-user",
        visibility: "public",
        has_password: false,
        capacity: { min: 2, max: 3 },
        status: "waiting",
        room_event_seq: 1,
        expires_at: null,
        row_version: 1,
      },
      room_event_seq: 1,
      game_id: null,
    } satisfies RoomJoinResponse);
    renderInvitePage();

    expect(await screen.findByRole("heading", { name: "Invitation Room" })).toBeVisible();
    expect(screen.getByText("Script")).toBeVisible();
    expect(screen.getByText("1 / 3")).toBeVisible();

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "确认加入" }));

    expect(await screen.findByText("Room Joined")).toBeVisible();
    expect(api.resolveInvitation).toHaveBeenCalledWith({ invitation_token: TOKEN });
    expect(api.joinRoom).toHaveBeenCalledWith(ROOM_ID, { invitation_token: TOKEN });
  });

  it("requires login and preserves the invitation return route", async () => {
    api.resolveInvitation.mockResolvedValue(invitation({ requires_login: true }));
    api.useSessionQuery.mockReturnValue({
      data: undefined,
      isError: true,
      error: authError("AUTH_REQUIRED"),
    });
    renderInvitePage();

    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "登录或注册后加入" }));

    expect(
      await screen.findByText(`Login ${JSON.stringify({ from: `/invite/${TOKEN}` })}`),
    ).toBeVisible();
    expect(api.joinRoom).not.toHaveBeenCalled();
  });

  it("requires a room password for password-protected invitations", async () => {
    api.resolveInvitation.mockResolvedValue(invitation({ requires_password: true }));
    api.joinRoom.mockResolvedValue({
      member: {
        id: "member-id",
        user_id: "player-user",
        public_no: "MVPLAYER",
        nickname: "Player",
        avatar_url: null,
        seat_no: 2,
        room_role: "player",
        member_status: "joined",
        ready_at: null,
        joined_at: "2026-12-04T00:00:00Z",
      },
      room_projection: {
        id: ROOM_ID,
        game_type: "script_murder",
        script_version_id: "01M8GQGJA128VTV6YANV7T3D75",
        title: "Invitation Room",
        host_user_id: "host-user",
        visibility: "private",
        has_password: true,
        capacity: { min: 2, max: 3 },
        status: "waiting",
        room_event_seq: 1,
        expires_at: null,
        row_version: 1,
      },
      room_event_seq: 1,
      game_id: null,
    } satisfies RoomJoinResponse);
    renderInvitePage();

    const user = userEvent.setup();
    const password = await screen.findByLabelText("房间密码");
    expect(password).toBeRequired();
    await user.type(password, "secret-password");
    await user.click(screen.getByRole("button", { name: "确认加入" }));

    await waitFor(() => {
      expect(api.joinRoom).toHaveBeenCalledWith(ROOM_ID, {
        invitation_token: TOKEN,
        password: "secret-password",
      });
    });
  });

  it.each([
    ["INVITATION_EXPIRED", "邀请已过期或已用完。请向房主重新获取。"],
    ["INVITATION_INVALID", "邀请无效，或你没有被授权使用该邀请。"],
    ["ROOM_CLOSED", "房间已关闭或已过期。"],
    ["ROOM_NOT_WAITING", "房间已经进入游戏，无法通过邀请加入。"],
    ["ROOM_FULL", "房间座位已满。"],
  ])("explains an unavailable invitation for %s", async (code, expected) => {
    api.resolveInvitation.mockRejectedValue(authError(code));
    renderInvitePage();

    expect(await screen.findByRole("alert")).toHaveTextContent(expected);
    expect(screen.queryByRole("button", { name: "确认加入" })).not.toBeInTheDocument();
  });

  it("shows join failures without replacing the invitation", async () => {
    api.resolveInvitation.mockResolvedValue(invitation());
    api.joinRoom.mockRejectedValue(authError("ROOM_FULL"));
    renderInvitePage();

    await userEvent.setup().click(await screen.findByRole("button", { name: "确认加入" }));

    expect(await screen.findByRole("alert")).toHaveTextContent("Request failed.");
    expect(screen.getByRole("button", { name: "确认加入" })).toBeVisible();
  });
});
