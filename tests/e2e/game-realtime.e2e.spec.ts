import { expect, test, type Page } from "@playwright/test";

async function registerViaUi(page: Page, nickname: string): Promise<void> {
  await page.goto("/login");
  await page.getByRole("button", { name: "注册" }).click();
  const email = `e2e-${crypto.randomUUID().replaceAll("-", "").slice(0, 16)}@example.com`;
  await page.getByLabel("玩家昵称").fill(nickname);
  await page.getByLabel("邮箱").fill(email);
  await page.getByLabel("密码").fill("correct-password");
  await page.getByRole("checkbox", { name: /我同意服务条款/ }).check();
  await page.getByRole("button", { name: "创建账号并进入" }).click();
  await expect(page.getByRole("heading", { name: "找到案件，召集玩家。" })).toBeVisible();
}

async function trackRealtimeSockets(page: Page): Promise<void> {
  await page.addInitScript(() => {
    const globalWindow = window as typeof window & {
      __mvRealtimeSockets?: WebSocket[];
    };
    globalWindow.__mvRealtimeSockets = [];
    const NativeWebSocket = window.WebSocket;

    class TrackedWebSocket extends NativeWebSocket {
      constructor(url: string | URL, protocols?: string | string[]) {
        super(url, protocols);
        if (String(url).includes("/ws/v1")) {
          globalWindow.__mvRealtimeSockets!.push(this);
        }
      }
    }

    window.WebSocket = TrackedWebSocket;
  });
}

async function openRealtimeSockets(page: Page): Promise<number> {
  return page.evaluate(
    () =>
      (
        window as typeof window & { __mvRealtimeSockets?: WebSocket[] }
      ).__mvRealtimeSockets?.filter((socket) => socket.readyState === WebSocket.OPEN).length ??
      0,
  );
}

test("game realtime propagates search completion and reconnects", async ({
  page,
  browser,
}) => {
  test.setTimeout(240_000);
  await trackRealtimeSockets(page);

  await registerViaUi(page, "实时游戏房主");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;

  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteCode = page.locator("code").filter({ hasText: "/invite/" });
  await expect(inviteCode).toHaveCount(1);
  const inviteURL = (await inviteCode.textContent())!.trim();

  const contextB = await browser.newContext();
  const pageB = await contextB.newPage();
  trackRealtimeSockets(pageB);
  await registerViaUi(pageB, "实时游戏玩家");
  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));

  await expect(page.getByRole("main").getByText("实时游戏玩家", { exact: true })).toBeVisible();
  await pageB.getByRole("button", { name: "我已准备" }).click();
  await expect(page.getByText("1 已准备")).toBeVisible();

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
  await expect(page.getByRole("heading", { name: "阅读角色档案" })).toBeVisible();
  await expect(pageB.getByRole("heading", { name: "阅读角色档案" })).toBeVisible();

  await expect.poll(() => openRealtimeSockets(pageB), { timeout: 15_000 }).toBeGreaterThanOrEqual(1);

  // GamePage now owns a game-scoped mvws.v1 connection. With it open, polling
  // is disabled; the subsequent cross-player update must arrive through event
  // invalidation rather than the old interval.
  await expect.poll(() => openRealtimeSockets(page), { timeout: 15_000 }).toBeGreaterThanOrEqual(1);

  await expect(async () => {
    await page.getByRole("button", { name: "完成阅读" }).click();
    await expect(page.getByRole("button", { name: "完成阅读" })).toBeHidden({
      timeout: 4_000,
    });
  }).toPass({ timeout: 30_000 });
  await expect(async () => {
    await pageB.getByRole("button", { name: "完成阅读" }).click();
    await expect(page.getByRole("heading", { name: "开场陈述" })).toBeVisible({
      timeout: 10_000,
    });
  }).toPass({ timeout: 45_000 });
  await expect(pageB.getByRole("heading", { name: "开场陈述" })).toBeVisible({
    timeout: 15_000,
  });

  await page.getByRole("button", { name: "进入下一阶段" }).click();
  await expect(page.getByRole("heading", { name: "雾港搜证" })).toBeVisible();
  await expect(pageB.getByRole("heading", { name: "雾港搜证" })).toBeVisible({
    timeout: 15_000,
  });

  await page
    .getByRole("article")
    .filter({ hasText: "船长室抽屉" })
    .getByRole("button", { name: "搜查" })
    .click();
  await expect(page.getByText("本阶段剩余搜证次数：0")).toBeVisible({ timeout: 15_000 });

  
  // A clue event is player-private by ACL. B obtains the new authoritative
  // projection through the existing REST refresh path before acting.
  await pageB.reload();
  await expect(pageB.getByRole("heading", { name: "雾港搜证" })).toBeVisible({ timeout: 15_000 });
  await expect(pageB.getByRole("article").filter({ hasText: "船长室抽屉" }).getByText("EXHAUSTED")).toBeVisible({ timeout: 15_000 });

  // Force a real reconnect. The client gets a new one-shot ticket and snapshot.
  await page.evaluate(() => {
    const sockets =
      (window as typeof window & { __mvRealtimeSockets?: WebSocket[] }).__mvRealtimeSockets ?? [];
    sockets
      .filter((socket) => socket.readyState === WebSocket.OPEN)
      .forEach((socket) => socket.close());
  });
  await expect.poll(() => openRealtimeSockets(page), { timeout: 20_000 }).toBeGreaterThanOrEqual(1);
  await expect
    .poll(
      () =>
        page.evaluate(
          () =>
            (window as typeof window & { __mvRealtimeSockets?: WebSocket[] })
              .__mvRealtimeSockets?.length ?? 0,
        ),
      { timeout: 20_000 },
    )
    .toBeGreaterThanOrEqual(2);

  // The viewer-directed game event reaches A through the reconnected stream.
  await pageB
    .getByRole("article")
    .filter({ hasText: "码头记录柜" })
    .getByRole("button", { name: "搜查" })
    .click();
  await expect(page.getByRole("heading", { name: "最终投票" })).toBeVisible({
    timeout: 15_000,
  });
  await expect(pageB.getByRole("heading", { name: "最终投票" })).toBeVisible({
    timeout: 15_000,
  });

  await contextB.close();
});




