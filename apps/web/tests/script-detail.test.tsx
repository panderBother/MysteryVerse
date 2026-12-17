import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SESSION_QUERY_KEY } from "../src/features/auth/api";
import type { PublicScriptDetail } from "../src/features/script/api";
import type {
  RoomCreateRequest,
  RoomCreateResponse,
  ScriptCatalogPage,
} from "../src/generated/contracts";
import { LobbyPage } from "../src/pages/lobby/LobbyPage";
import { ScriptDetailPage } from "../src/pages/script/ScriptDetailPage";

const api = vi.hoisted(() => ({
  createRoom: vi.fn(),
  getPublicScriptDetail: vi.fn(),
  listPublicRooms: vi.fn(),
  listPublishedScripts: vi.fn(),
}));

const http = vi.hoisted(() => ({
  http: {
    get: vi.fn(),
    post: vi.fn(),
  },
}));

vi.mock("../src/features/script/api", () => api);
vi.mock("../src/features/room/api", () => api);
vi.mock("../src/api/http", () => http);

const scriptDetail: PublicScriptDetail = {
  script: {
    script_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
    title: "雾港最后一班船",
    summary: "一艘没有归期的船。",
    game_type: "script_murder",
    source_kind: "system_seed",
    rights_type: "original",
    status: "published",
    cover_asset_uri: "https://example.com/cover.jpg",
    language: "zh-CN",
    content_rating: "16+",
    min_players: 2,
    max_players: 4,
    duration_minutes: 90,
    difficulty: "standard",
    ai_assisted_ratio_bp: 0,
    created_at: "2026-12-01T00:00:00Z",
    updated_at: "2026-12-01T00:00:00Z",
  },
  version: {
    version_id: "01M8GQGJA128VTV6YANV7T3D75",
    script_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
    version_no: 3,
    version_kind: "release",
    status: "published_public",
    schema_version: "1.0.0",
    validation_status: "passed",
    blocking_issue_count: 0,
    created_at: "2026-12-01T00:00:00Z",
    frozen_at: "2026-12-01T00:00:00Z",
    published_at: "2026-12-01T00:00:00Z",
    row_version: 7,
  },
  content: {
    characters: [
      {
        character_id: "01M8GQGJA9X8J8FV38K7QA5QTC",
        character_key: "killer",
        display_name: "林舟",
        role_class: "player_role",
        public_profile: "值夜人。",
        public_goals: ["避开指认"],
        sort_order: 1,
      },
    ],
    search_points: [
      {
        search_point_id: "01M8GQGJAB268F17P52QPYYB0X",
        title: "船长室抽屉",
        public_description: "抽屉残留票根。",
        max_searches: 1,
      },
    ],
  },
};

const roomResult: RoomCreateResponse = {
  room: {
    id: "01M8GQGJ9N7M5FJ5KDQEMEPBE9",
    game_type: "script_murder",
    script_version_id: scriptDetail.version.version_id,
    title: "雾港最后一班船 · 玩家的房间",
    host_user_id: "host-user",
    visibility: "public",
    has_password: false,
    capacity: { min: 2, max: 4 },
    status: "waiting",
    room_event_seq: 1,
    expires_at: null,
    row_version: 1,
  },
  member: {
    id: "member-host",
    user_id: "host-user",
    public_no: "MVHOST",
    nickname: "玩家",
    avatar_url: null,
    seat_no: 1,
    room_role: "host",
    member_status: "joined",
    ready_at: null,
    joined_at: "2026-12-01T00:00:00Z",
  },
  invite_hint: { code_enabled: false },
  room_event_seq: 1,
};

const catalog: ScriptCatalogPage = {
  items: [
    {
      script_id: scriptDetail.script.script_id,
      owner_user_id: "owner-user",
      title: scriptDetail.script.title,
      summary: scriptDetail.script.summary ?? null,
      game_type: "script_murder",
      cover_asset_uri: scriptDetail.script.cover_asset_uri ?? null,
      language: "zh-CN",
      content_rating: "16+",
      min_players: 2,
      max_players: 4,
      duration_minutes: 90,
      difficulty: "standard",
      script_version_id: scriptDetail.version.version_id,
      version_no: 3,
      schema_version: "1.0.0",
      created_at: "2026-12-01T00:00:00Z",
      updated_at: "2026-12-01T00:00:00Z",
    },
  ],
  next_cursor: null,
};

function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
}

function renderRoutes(initialEntry = "/scripts/script-id") {
  const queryClient = createQueryClient();
  queryClient.setQueryData(SESSION_QUERY_KEY, {
    user: { id: "host-user", public_no: "MVHOST", status: "active" },
    profile: {
      nickname: "玩家",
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
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route element={<LobbyPage />} path="/" />
          <Route element={<ScriptDetailPage />} path="/scripts/:scriptId" />
          <Route element={<p>Waiting room</p>} path="/rooms/:roomId" />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("ScriptDetailPage", () => {
  beforeEach(() => {
    api.getPublicScriptDetail.mockReset();
    api.createRoom.mockReset();
    api.listPublicRooms.mockReset();
    api.listPublishedScripts.mockReset();
    http.http.get.mockReset();
    api.getPublicScriptDetail.mockResolvedValue(scriptDetail);
    api.listPublishedScripts.mockResolvedValue(catalog);
  });

  it("renders public metadata and previews", async () => {
    renderRoutes();

    expect(await screen.findByRole("heading", { name: scriptDetail.script.title })).toBeVisible();
    expect(screen.getByText("值夜人。")).toBeVisible();
    expect(screen.getByText("避开指认")).toBeVisible();
    expect(screen.getByText("船长室抽屉")).toBeVisible();
    expect(screen.getByAltText("雾港最后一班船 剧本封面")).toHaveAttribute(
      "src",
      "https://example.com/cover.jpg",
    );
  });

  it("renders placeholders for missing cover and summary", async () => {
    api.getPublicScriptDetail.mockResolvedValue({
      ...scriptDetail,
      script: {
        ...scriptDetail.script,
        cover_asset_uri: null,
        summary: null,
      },
    });
    renderRoutes();

    expect(await screen.findByText("CASE FILE")).toBeVisible();
    expect(screen.getByText("暂无简介。")).toBeVisible();
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
  });

  it("supports retry after a failed detail request", async () => {
    api.getPublicScriptDetail
      .mockRejectedValueOnce(new Error("network"))
      .mockResolvedValueOnce(scriptDetail);
    const user = userEvent.setup();
    renderRoutes();

    expect(await screen.findByRole("alert")).toBeVisible();
    await user.click(screen.getByRole("button", { name: /重试/ }));

    expect(await screen.findByRole("heading", { name: scriptDetail.script.title })).toBeVisible();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("prevents duplicate create-room submissions while pending", async () => {
    api.createRoom.mockImplementation(() => new Promise<RoomCreateResponse>(() => undefined));
    const user = userEvent.setup();
    renderRoutes();

    const button = await screen.findByRole("button", { name: /创建房间/ });
    await user.click(button);

    expect(await screen.findByRole("button", { name: /正在创建…/ })).toBeDisabled();
    await user.click(button);
    expect(api.createRoom).toHaveBeenCalledTimes(1);
  });

  it("shows create-room errors without navigating", async () => {
    api.createRoom.mockRejectedValueOnce(new Error("denied"));
    const user = userEvent.setup();
    renderRoutes();

    await user.click(await screen.findByRole("button", { name: /创建房间/ }));

    expect(await screen.findByRole("alert")).toBeVisible();
    expect(screen.queryByText("Waiting room")).not.toBeInTheDocument();
  });

  it("creates a room from the active published version and navigates", async () => {
    api.createRoom.mockResolvedValueOnce(roomResult);
    const user = userEvent.setup();
    renderRoutes();

    await user.click(await screen.findByRole("button", { name: /创建房间/ }));
    const input: RoomCreateRequest = {
      script_version_id: scriptDetail.version.version_id,
      game_type: scriptDetail.script.game_type,
      title: "雾港最后一班船 · 玩家的房间",
      visibility: "public",
      capacity: {
        min: scriptDetail.script.min_players,
        max: scriptDetail.script.max_players,
      },
      mode_config: {},
      privacy_confirmed: true,
    };

    expect(api.createRoom).toHaveBeenCalledTimes(1);
    expect(api.createRoom.mock.calls[0]?.[0]).toEqual(input);
    expect(await screen.findByText("Waiting room")).toBeVisible();
  });

  it("navigates from the lobby script title to script detail", async () => {
    api.listPublicRooms.mockResolvedValue({ items: [], next_cursor: null });
    http.http.get.mockImplementation((path: string) => {
      if (path === "/scripts?game_type=script_murder&limit=20") {
        return Promise.resolve(catalog);
      }
      throw new Error(`unexpected request: ${path}`);
    });
    const user = userEvent.setup();
    renderRoutes("/");

    const coverLink = await screen.findByRole("link", {
      name: "雾港最后一班船 剧本封面",
    });
    expect(coverLink).toHaveAttribute("href", "/scripts/01M8GQGJ9N7M5FJ5KDQEMEPBE8");
    await user.click(await screen.findByRole("link", { name: scriptDetail.script.title }));
    expect(await screen.findByRole("heading", { name: scriptDetail.script.title })).toBeVisible();
    expect(api.getPublicScriptDetail).toHaveBeenCalledWith("01M8GQGJ9N7M5FJ5KDQEMEPBE8");
    await waitFor(() => expect(screen.getByText("值夜人。")).toBeVisible());
  });
});
