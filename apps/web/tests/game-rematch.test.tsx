import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { GameProjection, ResultView, RoleView } from "../src/features/game/api";
import { GamePage } from "../src/pages/game/GamePage";

const api = vi.hoisted(() => ({
  advancePhase: vi.fn(),
  completeReading: vi.fn(),
  getClues: vi.fn(),
  getGameProjection: vi.fn(),
  getGameSnapshot: vi.fn(),
  getGameResult: vi.fn(),
  getMyRole: vi.fn(),
  getSearchPoints: vi.fn(),
  getVotes: vi.fn(),
  leaveGame: vi.fn(),
  pauseGame: vi.fn(),
  requestRematch: vi.fn(),
  resumeGame: vi.fn(),
  searchClue: vi.fn(),
  submitVote: vi.fn(),
}));

vi.mock("../src/features/game/api", () => api);

const projection: GameProjection = {
  game_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE8",
  room_id: "01M8GQGJ9N7M5FJ5KDQEMEPBE9",
  game_type: "script_murder",
  status: "completed",
  state_version: 20,
  event_seq: 30,
  viewer: {
    player_id: "player-one",
    role_id: "role-one",
  },
  phase: {
    key: "vote",
    type: "vote",
    title: "最终指认",
    started_at: "2026-12-01T00:00:00Z",
    deadline_at: null,
    paused: false,
  },
  players: [
    {
      player_id: "player-one",
      seat_no: 1,
      display_name: "Player One",
      status: "active",
      reading_complete: true,
    },
    {
      player_id: "player-two",
      seat_no: 2,
      display_name: "Player Two",
      status: "active",
      reading_complete: true,
    },
  ],
  public_state: {},
  private_state: {},
  available_actions: [],
  viewer_capabilities: [],
};

const role: RoleView = {
  player_id: "player-one",
  role_id: "role-one",
  character_id: "character-one",
  display_name: "林岚",
  faction: "civilian",
  private_script: "角色正文",
  public_profile: "公开档案",
  goals: ["找出凶手"],
  search_quota: {
    used: 1,
    remaining: 0,
  },
  available_actions: [],
};

const result: ResultView = {
  result_id: "result-one",
  status: "completed",
  result_code: "murder_solved",
  winner_team: "innocents",
  summary: {},
  result_hash: "hash",
  revealed_roles: [],
  ai_review_status: "pending",
};

const rematchResult = {
  source_game_id: projection.game_id,
  room: {
    id: "new-room",
    game_type: "script_murder",
    script_version_id: "script-version",
    title: "Rematch Room",
    host_user_id: "user-one",
    visibility: "private",
    has_password: false,
    capacity: { min: 2, max: 2 },
    status: "waiting",
    room_event_seq: 1,
    expires_at: null,
    row_version: 1,
  },
  host: {
    id: "new-member",
    user_id: "user-one",
    public_no: "MVUSER",
    nickname: "User One",
    avatar_url: null,
    seat_no: 1,
    room_role: "host",
    member_status: "joined",
    ready_at: null,
    joined_at: "2026-12-01T00:00:00Z",
  },
  participant_candidates: [],
  room_event_seq: 1,
  replay: false,
};

function renderGamePage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/games/game-id"]}>
        <Routes>
          <Route element={<GamePage />} path="/games/:gameId" />
          <Route element={<p>Rematch waiting room</p>} path="/rooms/:roomId" />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("GamePage rematch", () => {
  let resolveRematch: ((value: unknown) => void) | undefined;

  beforeEach(() => {
    api.getGameProjection.mockResolvedValue(projection);
    api.getGameSnapshot.mockResolvedValue({ projection });
    api.getMyRole.mockResolvedValue(role);
    api.getClues.mockResolvedValue({ items: [], next_cursor: null });
    api.getGameResult.mockResolvedValue(result);
    api.requestRematch.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveRematch = resolve;
        }),
    );
  });

  it("requests a rematch and navigates to the new room", async () => {
    const user = userEvent.setup();
    renderGamePage();

    const rematchButton = await screen.findByRole("button", { name: "再开同剧本" });
    await user.click(rematchButton);
    expect(screen.getByRole("button", { name: "正在创建新房间…" })).toBeDisabled();

    resolveRematch?.(rematchResult);
    await waitFor(() => {
      expect(api.requestRematch).toHaveBeenCalledTimes(1);
      expect(api.requestRematch.mock.calls[0]?.[0]).toBe("game-id");
      expect(api.requestRematch.mock.calls[0]?.[1]).toHaveProperty("idempotencyKey");
      expect(screen.getByText("Rematch waiting room")).toBeVisible();
    });
  });

  it("reuses the same idempotency key after a failed attempt", async () => {
    api.requestRematch
      .mockRejectedValueOnce(new Error("network"))
      .mockResolvedValueOnce(rematchResult);
    const user = userEvent.setup();
    renderGamePage();

    const rematchButton = await screen.findByRole("button", { name: "再开同剧本" });
    await user.click(rematchButton);
    await waitFor(() => {
      expect(screen.getByRole("alert")).toBeVisible();
    });

    await user.click(rematchButton);
    await waitFor(() => {
      expect(screen.getByText("Rematch waiting room")).toBeVisible();
    });

    expect(api.requestRematch).toHaveBeenCalledTimes(2);
    expect(api.requestRematch.mock.calls[0]?.[0]).toBe("game-id");
    expect(api.requestRematch.mock.calls[1]?.[0]).toBe("game-id");
    expect(api.requestRematch.mock.calls[1]?.[1]).toEqual(api.requestRematch.mock.calls[0]?.[1]);
  });
});
