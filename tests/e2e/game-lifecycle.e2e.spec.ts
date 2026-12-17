import {
  expect,
  test,
  type APIRequestContext,
  type BrowserContext,
  type Page,
} from "@playwright/test";

function originOf(page: Page): string {
  const baseURL = test.info().project.use.baseURL;
  if (!baseURL) {
    throw new Error("Playwright baseURL is not configured.");
  }
  return new URL(baseURL).origin;
}

async function registerViaUi(
  page: Page,
  nickname: string,
): Promise<{ email: string; password: string }> {
  await page.goto("/login");
  await page.getByRole("button", { name: "注册" }).click();
  const email = `e2e-${crypto.randomUUID().replaceAll("-", "").slice(0, 16)}@example.com`;
  await page.getByLabel("玩家昵称").fill(nickname);
  await page.getByLabel("邮箱").fill(email);
  await page.getByLabel("密码").fill("correct-password");
  await page.getByRole("checkbox", { name: /我同意服务条款/ }).check();
  await page.getByRole("button", { name: "创建账号并进入" }).click();
  await expect(
    page.getByRole("heading", { name: "找到案件，召集玩家。" }),
  ).toBeVisible();
  return { email, password: "correct-password" };
}

interface GameProjection {
  state_version: number;
  status: string;
  phase: { key: string; type: string; title: string };
  viewer: { player_id: string };
  players: Array<{ player_id: string; display_name: string }>;
}

async function getProjection(
  request: APIRequestContext,
  origin: string,
  gameID: string,
): Promise<GameProjection> {
  const response = await request.get(`/api/v1/games/${gameID}/projection`, {
    headers: { Origin: origin },
  });
  expect(response.ok(), await response.text()).toBe(true);
  const payload = (await response.json()) as { data: GameProjection };
  return payload.data;
}

async function myRoleName(gamePage: Page): Promise<string> {
  const section = gamePage
    .locator("section")
    .filter({ hasText: "PRIVATE ROLE FILE" })
    .first();
  const heading = section.locator("h2").first();
  await expect(heading).toBeVisible();
  return (await heading.textContent())!.trim();
}

test("two players complete the demo case lifecycle from room creation to rematch", async ({
  page,
  browser,
}) => {
  test.setTimeout(300_000);
  const origin = originOf(page);

  // ---- Stage 1: register, create, invite and join -------------------------
  await registerViaUi(page, "玩家阿岚");
  const contextB: BrowserContext = await browser.newContext();
  const pageB = await contextB.newPage();
  await registerViaUi(pageB, "玩家白舟");

  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;

  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteCode = page.locator("code").filter({ hasText: "/invite/" });
  await expect(inviteCode).toHaveCount(1);
  const inviteURL = (await inviteCode.textContent())!.trim();
  expect(inviteURL).toContain("/invite/");

  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));

  await expect(
    page.getByRole("main").getByText("玩家阿岚", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("main").getByText("玩家白舟", { exact: true }),
  ).toBeVisible();
  await expect(
    pageB.getByRole("main").getByText("玩家阿岚", { exact: true }),
  ).toBeVisible();
  await expect(
    pageB.getByRole("main").getByText("玩家白舟", { exact: true }),
  ).toBeVisible();

  // Ready / unready cycle for the guest.
  await pageB.getByRole("button", { name: "我已准备" }).click();
  await expect(pageB.getByRole("button", { name: "取消准备" })).toBeVisible();
  await expect(page.getByText("1 已准备")).toBeVisible();
  await pageB.getByRole("button", { name: "取消准备" }).click();
  await expect(pageB.getByRole("button", { name: "我已准备" })).toBeVisible();
  await expect(page.getByText("0 已准备")).toBeVisible();
  await pageB.getByRole("button", { name: "我已准备" }).click();
  await expect(pageB.getByRole("button", { name: "取消准备" })).toBeVisible();

  // Host readies and starts the game. Concurrent ready events can invalidate the
  // optimistic expected seq, so the click is retried until the state confirms.
  await expect(async () => {
    if (
      await page
        .getByRole("button", { name: "我已准备" })
        .isVisible()
        .catch(() => false)
    ) {
      await page.getByRole("button", { name: "我已准备" }).click();
    }
    await expect(page.getByText("全部玩家已准备，房主可以开局。")).toBeVisible({
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  await expect(async () => {
    await page.getByRole("button", { name: "开始游戏" }).click();
    await expect(page).toHaveURL(/\/games\/[0-9A-HJKMNP-TV-Z]{26}$/, {
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  const gameID = page.url().split("/").at(-1)!;
  await pageB.goto(`/games/${gameID}`);
  await expect(pageB).toHaveURL(new RegExp(`/games/${gameID}$`));

  // ---- Stage 2: initialization, private info and recovery ----------------
  await expect(
    page.getByRole("heading", { name: "阅读角色档案" }),
  ).toBeVisible();
  await expect(
    pageB.getByRole("heading", { name: "阅读角色档案" }),
  ).toBeVisible();

  const roleA = await myRoleName(page);
  const roleB = await myRoleName(pageB);
  expect(["林舟", "许岚"]).toContain(roleA);
  expect(["林舟", "许岚"]).toContain(roleB);
  expect(roleA).not.toEqual(roleB);
  const killerPage = roleA === "林舟" ? page : pageB;
  const civilianPage = roleA === "林舟" ? pageB : page;

  // Private role files are viewer-scoped.
  await expect(page.getByText("私密剧本")).toBeVisible();
  await expect(pageB.getByText("私密剧本")).toBeVisible();

  // Unauthorized outsider cannot access the game or private role data.
  const contextC: BrowserContext = await browser.newContext();
  const outsiderRegister = await contextC.request.post(
    "/api/v1/auth/register",
    {
      headers: { Origin: origin, "Idempotency-Key": crypto.randomUUID() },
      data: {
        provider: "email",
        identifier: `e2e-${crypto.randomUUID().replaceAll("-", "").slice(0, 16)}@example.com`,
        password: "correct-password",
        nickname: "局外观察者",
        terms_version: "2026-11",
        privacy_version: "2026-11",
      },
    },
  );
  expect(outsiderRegister.ok()).toBe(true);
  const outsiderRole = await contextC.request.get(
    `/api/v1/games/${gameID}/murder/me`,
    {
      headers: { Origin: origin },
    },
  );
  expect(outsiderRole.status()).toBe(403);
  const outsiderProjection = await contextC.request.get(
    `/api/v1/games/${gameID}/projection`,
    {
      headers: { Origin: origin },
    },
  );
  expect(outsiderProjection.status()).toBe(403);
  await contextC.close();

  // Refresh restores the same game state for both players.
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "阅读角色档案" }),
  ).toBeVisible();
  await pageB.reload();
  await expect(
    pageB.getByRole("heading", { name: "阅读角色档案" }),
  ).toBeVisible();

  // ---- Stage 3: read phase ----------------------------------------------
  await expect(async () => {
    await page.getByRole("button", { name: "完成阅读" }).click();
    await expect(page.getByRole("button", { name: "完成阅读" })).toBeHidden({
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  await expect(async () => {
    await pageB.getByRole("button", { name: "完成阅读" }).click();
    await expect(pageB.getByRole("heading", { name: "开场陈述" })).toBeVisible({
      timeout: 10_000,
    });
  }).toPass({ timeout: 45_000 });

  // Reading completion auto-advances into the opening phase.
  await expect(page.getByRole("heading", { name: "开场陈述" })).toBeVisible({
    timeout: 15_000,
  });
  await expect(pageB.getByRole("heading", { name: "开场陈述" })).toBeVisible({
    timeout: 15_000,
  });

  // Only the host sees the phase control.
  await expect(
    page.getByRole("button", { name: "进入下一阶段" }),
  ).toBeVisible();
  await expect(pageB.getByRole("button", { name: "进入下一阶段" })).toHaveCount(
    0,
  );
  await page.getByRole("button", { name: "进入下一阶段" }).click();
  await expect(page.getByRole("heading", { name: "雾港搜证" })).toBeVisible();
  await expect(pageB.getByRole("heading", { name: "雾港搜证" })).toBeVisible();

  // Search phase: each player uses a distinct SearchPoint and its private clue.
  await expect(async () => {
    await page
      .getByRole("article")
      .filter({ hasText: "船长室抽屉" })
      .getByRole("button", { name: "搜查" })
      .click();
    await expect(page.getByText("本阶段剩余搜证次数：0")).toBeVisible({
      timeout: 6_000,
    });
  }).toPass({ timeout: 45_000 });
  await expect(page.getByText("尚未发现你有权查看的线索。")).toBeHidden({
    timeout: 15_000,
  });
  // Invalid action leaves the authoritative state version unchanged while A's
  // consumed quota still leaves B one independent search.
  const versionBeforeInvalid = (
    await getProjection(contextB.request, origin, gameID)
  ).state_version;
  const invalidVote = await contextB.request.post(
    `/api/v1/games/${gameID}/murder/votes`,
    {
      headers: {
        Origin: origin,
        "Idempotency-Key": crypto.randomUUID(),
        "Content-Type": "application/json",
      },
      data: {
        target_player_id: "",
        abstain: true,
        expected_version: versionBeforeInvalid,
        client_request_id: crypto.randomUUID(),
        round_key: "vote",
      },
    },
  );
  expect(invalidVote.ok()).toBe(false);
  const versionAfterInvalid = (
    await getProjection(contextB.request, origin, gameID)
  ).state_version;
  expect(versionAfterInvalid).toBe(versionBeforeInvalid);

  // B searches the other point. Runtime auto-advances only after both players
  // have exhausted their own quota.
  await expect(async () => {
    await pageB
      .getByRole("article")
      .filter({ hasText: "码头记录柜" })
      .getByRole("button", { name: "搜查" })
      .click();
    await expect(pageB.getByText("装卸记录残页")).toBeVisible({
      timeout: 6_000,
    });
  }).toPass({ timeout: 45_000 });
  await expect(pageB.getByText("尚未发现你有权查看的线索。")).toBeHidden({
    timeout: 15_000,
  });
  await expect(page.getByRole("heading", { name: "最终投票" })).toBeVisible({
    timeout: 15_000,
  });
  await expect(pageB.getByRole("heading", { name: "最终投票" })).toBeVisible();

  // Vote phase: accusation requires an explicit target.
  await expect(
    civilianPage.getByRole("button", { name: "提交指控" }),
  ).toBeDisabled();
  await civilianPage
    .getByRole("button", { name: /\d+\. / })
    .first()
    .click();
  await expect(
    civilianPage.getByRole("button", { name: "提交指控" }),
  ).toBeEnabled();

  // Killer abstains, civilian accuses the killer -> murder_solved.
  await expect(async () => {
    await killerPage.getByRole("button", { name: "弃权" }).click();
    await expect(killerPage.getByText(/已提交 1\/2/)).toBeVisible({
      timeout: 6_000,
    });
  }).toPass({ timeout: 45_000 });
  await expect(async () => {
    await civilianPage.getByRole("button", { name: "提交指控" }).click();
    await expect(
      civilianPage.getByRole("heading", { name: "游戏结算" }),
    ).toBeVisible({ timeout: 8_000 });
  }).toPass({ timeout: 45_000 });

  // ---- Stage 4: settlement ----------------------------------------------
  await expect(page.getByRole("heading", { name: "游戏结算" })).toBeVisible({
    timeout: 20_000,
  });
  await expect(pageB.getByRole("heading", { name: "游戏结算" })).toBeVisible({
    timeout: 20_000,
  });
  await expect(page.getByText("murder_solved")).toBeVisible();
  await expect(page.getByText("innocents")).toBeVisible();
  await expect(page.getByText("林舟").first()).toBeVisible();
  await expect(page.getByText("许岚").first()).toBeVisible();

  // Actions are rejected once the game has ended.
  const endedVersion = (await getProjection(contextB.request, origin, gameID))
    .state_version;
  const lateAction = await contextB.request.post(
    `/api/v1/games/${gameID}/murder/reading-complete`,
    {
      headers: {
        Origin: origin,
        "Idempotency-Key": crypto.randomUUID(),
        "Content-Type": "application/json",
      },
      data: { expected_version: endedVersion },
    },
  );
  expect(lateAction.ok()).toBe(false);

  // Result survives a full page refresh.
  await pageB.reload();
  await expect(pageB.getByRole("heading", { name: "游戏结算" })).toBeVisible();
  await expect(pageB.getByText("murder_solved")).toBeVisible();

  // ---- Stage 5: history --------------------------------------------------
  const historyOutcomes: Array<[Page, string]> =
    roleA === "林舟"
      ? [
          [page, "失败"],
          [pageB, "胜利"],
        ]
      : [
          [page, "胜利"],
          [pageB, "失败"],
        ];
  for (const [historyPage, outcome] of historyOutcomes) {
    await historyPage.goto("/me/history");
    await expect(
      historyPage.getByRole("heading", { name: "游戏历史" }),
    ).toBeVisible();
    await expect(historyPage.getByText("雾港最后一班船")).toBeVisible();
    await expect(historyPage.getByText(outcome).first()).toBeVisible();
    await historyPage.getByRole("link", { name: /雾港最后一班船/ }).click();
    await expect(historyPage).toHaveURL(new RegExp(`/me/history/${gameID}$`));
    await expect(historyPage.getByText("murder_solved")).toBeVisible();
  }

  // ---- Stage 6: rematch --------------------------------------------------
  await page.goto(`/games/${gameID}`);
  await expect(page.getByRole("heading", { name: "游戏结算" })).toBeVisible();
  const oldGame = await getProjection(page.request, origin, gameID);
  expect(oldGame.status).toBe("completed");
  const oldRoomResponse = await page.request.get(`/api/v1/rooms/${roomID}`, {
    headers: { Origin: origin },
  });
  expect(oldRoomResponse.ok()).toBe(true);
  const oldRoom = (
    (await oldRoomResponse.json()) as {
      data: { room: { script_version_id: string } };
    }
  ).data.room;

  await page.getByRole("button", { name: "再开同剧本" }).click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/, {
    timeout: 15_000,
  });
  const rematchRoomID = page.url().split("/").at(-1)!;
  expect(rematchRoomID).not.toEqual(roomID);
  await expect(page.getByText("· 再开")).toBeVisible();

  // Rematch room binds the same script version and old data stays untouched.
  const rematchRoomResponse = await page.request.get(
    `/api/v1/rooms/${rematchRoomID}`,
    {
      headers: { Origin: origin },
    },
  );
  expect(rematchRoomResponse.ok()).toBe(true);
  const rematchRoom = (
    (await rematchRoomResponse.json()) as {
      data: { room: { script_version_id: string } };
    }
  ).data.room;
  expect(rematchRoom.script_version_id).toEqual(oldRoom.script_version_id);
  const oldGameAfterRematch = await getProjection(page.request, origin, gameID);
  expect(oldGameAfterRematch.status).toBe("completed");
  expect(oldGameAfterRematch.state_version).toEqual(oldGame.state_version);

  // Guest joins the rematch room and ready state starts fresh.
  await pageB.goto(`/rooms/${rematchRoomID}`);
  await pageB.getByRole("button", { name: "加入房间" }).click();
  await expect(pageB.getByRole("button", { name: "我已准备" })).toBeVisible();
  await expect(page.getByText("0 已准备")).toBeVisible();

  // A fresh game session is independent from the finished one. Guest readies
  // first so the host's final ready can immediately satisfy the start gate.
  await expect(async () => {
    await pageB.getByRole("button", { name: "我已准备" }).click();
    await expect(pageB.getByRole("button", { name: "取消准备" })).toBeVisible({
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  await expect(async () => {
    if (
      await page
        .getByRole("button", { name: "我已准备" })
        .isVisible()
        .catch(() => false)
    ) {
      await page.getByRole("button", { name: "我已准备" }).click();
    }
    await expect(page.getByText("全部玩家已准备，房主可以开局。")).toBeVisible({
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  await expect(async () => {
    await page.getByRole("button", { name: "开始游戏" }).click();
    await expect(page).toHaveURL(/\/games\/[0-9A-HJKMNP-TV-Z]{26}$/, {
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  const rematchGameID = page.url().split("/").at(-1)!;
  await pageB.goto(`/games/${rematchGameID}`);
  await expect(pageB).toHaveURL(new RegExp(`/games/${rematchGameID}$`));
  await expect(
    page.getByRole("heading", { name: "阅读角色档案" }),
  ).toBeVisible();
  await expect(
    pageB.getByRole("heading", { name: "阅读角色档案" }),
  ).toBeVisible();

  const rematchOldGame = await getProjection(page.request, origin, gameID);
  expect(rematchOldGame.status).toBe("completed");
  const rematchNewGame = await getProjection(
    page.request,
    origin,
    rematchGameID,
  );
  expect(rematchNewGame.status).toBe("running");

  await contextB.close();
});
