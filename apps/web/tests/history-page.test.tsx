import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { HistoryDetailResponse, HistoryListResponse } from "../src/features/history/api";
import { HistoryDetailPage } from "../src/pages/history/HistoryDetailPage";
import { HistoryPage } from "../src/pages/history/HistoryPage";

const api = vi.hoisted(() => ({
  getHistory: vi.fn(),
  getHistoryDetail: vi.fn(),
}));

vi.mock("../src/features/history/api", () => api);

const stats = {
  total_games: 12,
  completed_games: 10,
  wins: 6,
  losses: 3,
  draws: 1,
};

const listResponse: HistoryListResponse = {
  items: [
    {
      game_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
      room_id: "room-1",
      game_type: "script_murder",
      game_status: "completed",
      script_id: "script-1",
      script_title: "Night Train",
      script_version_id: "version-1",
      result_code: "murder_solved",
      winner_team: "innocents",
      my_faction: "civilian",
      my_team: "innocents",
      outcome: "win",
      player_count: 6,
      started_at: "2026-12-01T10:00:00Z",
      finished_at: "2026-12-01T12:00:00Z",
      duration_seconds: 7200,
    },
  ],
  page: 2,
  page_size: 10,
  total: 12,
  stats,
};

const detailResponse: HistoryDetailResponse = {
  game_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
  room_id: "room-1",
  game_type: "script_murder",
  game_status: "completed",
  script_id: "script-1",
  script_title: "Night Train",
  script_version_id: "version-1",
  result_id: "result-1",
  result_code: "murder_solved",
  winner_team: "innocents",
  summary: { rounds: 3 },
  my_player_id: "player-me",
  my_role: { character_id: "character-me", role_name: "林岚", faction_key: "civilian" },
  players: [
    {
      player_id: "player-me",
      display_name: "Me",
      seat_no: 1,
      status: "active",
      role: { character_id: "character-me", role_name: "林岚", faction_key: "civilian" },
    },
    {
      player_id: "player-other",
      display_name: "Other",
      seat_no: 2,
      status: "active",
      role: { character_id: "character-other", role_name: "凶手", faction_key: "culprit" },
    },
    {
      player_id: "player-hidden",
      display_name: "Hidden",
      seat_no: 3,
      status: "active",
      role: null,
    },
  ],
  started_at: "2026-12-01T10:00:00Z",
  finished_at: "2026-12-01T12:00:00Z",
  settled_at: "2026-12-01T12:00:00Z",
  duration_seconds: 7200,
  outcome: "win",
};

function renderHistoryPage(initialEntry = "/me/history") {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route element={<HistoryPage />} path="/me/history" />
          <Route element={<HistoryDetailPage />} path="/me/history/:gameId" />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("HistoryPage", () => {
  beforeEach(() => {
    api.getHistory.mockResolvedValue(listResponse);
  });

  it("renders stats, items and pagination", async () => {
    renderHistoryPage();

    expect(await screen.findByText("Night Train")).toBeVisible();
    expect(screen.getByText(/第 1 \/ 2 页/)).toBeVisible();
    expect(screen.getByText("总局数")).toBeVisible();
    expect(api.getHistory).toHaveBeenCalledWith({ page: 1, pageSize: 10 });
    expect(screen.getByRole("link", { name: /Night Train/ })).toBeVisible();
  });

  it("loads the requested page through pagination controls", async () => {
    const user = userEvent.setup();
    renderHistoryPage();

    await screen.findByText("Night Train");
    const nextButton = screen.getByRole("button", { name: "下一页" });
    await user.click(nextButton);

    await waitFor(() => {
      expect(api.getHistory).toHaveBeenCalledWith({ page: 2, pageSize: 10 });
    });
  });

  it("shows an empty state with a lobby link when there is no history", async () => {
    api.getHistory.mockResolvedValue({
      items: [],
      page: 1,
      page_size: 10,
      total: 0,
      stats,
    });
    renderHistoryPage();

    expect(await screen.findByText("还没有历史对局")).toBeVisible();
    expect(screen.getByRole("link", { name: "返回游戏大厅" })).toBeVisible();
  });

  it("shows an error state and supports retry", async () => {
    api.getHistory.mockRejectedValueOnce(new Error("network"));
    api.getHistory.mockResolvedValueOnce(listResponse);
    const user = userEvent.setup();
    renderHistoryPage();

    expect(await screen.findByRole("alert")).toBeVisible();
    await user.click(screen.getByRole("button", { name: /重试/ }));

    expect(await screen.findByText("Night Train")).toBeVisible();
  });

  it("navigates to the detail page", async () => {
    const user = userEvent.setup();
    api.getHistoryDetail.mockResolvedValue(detailResponse);
    renderHistoryPage();

    await user.click(await screen.findByRole("link", { name: /Night Train/ }));

    expect(await screen.findByText("你胜利了")).toBeVisible();
    expect(api.getHistoryDetail).toHaveBeenCalledWith("01M8GQGJ9N7M5FJ5KDQEMEPBE8");
    expect(screen.getByText("RESULT SUMMARY")).toBeVisible();
  });
});

describe("HistoryDetailPage", () => {
  it("renders settlement details with authorized roles only", async () => {
    renderHistoryPage("/me/history/01M8GQGJ9N7M5FJ5KDQEMEPBE8");

    expect(await screen.findByText("Night Train")).toBeVisible();
    expect(screen.getByText("林岚 (YOU)")).toBeVisible();
    expect(screen.getByText("凶手")).toBeVisible();
    expect(screen.getByText("未揭示")).toBeVisible();
    expect(screen.getByText("平民阵营")).toBeVisible();
    expect(api.getHistoryDetail).toHaveBeenCalledWith("01M8GQGJ9N7M5FJ5KDQEMEPBE8");
  });

  it("renders an error state with a back link on failure", async () => {
    api.getHistoryDetail.mockRejectedValue(new Error("forbidden"));
    renderHistoryPage("/me/history/01M8GQGJ9N7M5FJ5KDQEMEPBE8");

    expect(await screen.findByText("无法读取对局详情")).toBeVisible();
    expect(screen.getByRole("link", { name: /返回历史列表/ })).toBeVisible();
  });
});
