import { expect, test, type Page } from "@playwright/test";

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

async function trackRoomWebSockets(page: Page): Promise<void> {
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
      ).__mvRealtimeSockets?.filter(
        (socket) => socket.readyState === WebSocket.OPEN,
      ).length ?? 0,
  );
}

test("room realtime propagates membership and reconnects after a dropped socket", async ({
  page,
  browser,
}) => {
  test.setTimeout(120_000);
  await trackRoomWebSockets(page);

  await registerViaUi(page, "实时房主");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;

  await expect
    .poll(() => openRealtimeSockets(page), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);

  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteCode = page.locator("code").filter({ hasText: "/invite/" });
  await expect(inviteCode).toHaveCount(1);
  const inviteURL = (await inviteCode.textContent())!.trim();

  const contextB = await browser.newContext();
  const pageB = await contextB.newPage();
  await trackRoomWebSockets(pageB);
  await registerViaUi(pageB, "实时玩家");
  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));

  // The host has REST polling disabled while realtime is open, so the guest
  // appearing here exercises the real room event -> Redis -> WS projection path.
  await expect(
    page.getByRole("main").getByText("实时玩家", { exact: true }),
  ).toBeVisible({ timeout: 15_000 });

  // Drop the socket and wait for a fresh authorized connection. A real ticket is
  // issued again, and the server sends another authoritative room snapshot.
  await page.evaluate(() => {
    const sockets =
      (window as typeof window & { __mvRealtimeSockets?: WebSocket[] })
        .__mvRealtimeSockets ?? [];
    sockets
      .filter((socket) => socket.readyState === WebSocket.OPEN)
      .forEach((socket) => socket.close());
  });
  await expect
    .poll(() => openRealtimeSockets(page), { timeout: 20_000 })
    .toBeGreaterThanOrEqual(1);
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

  // After reconnect, a second independent room event must still reach the host.
  await pageB.getByRole("button", { name: "我已准备" }).click();
  await expect(pageB.getByRole("button", { name: "取消准备" })).toBeVisible();
  await expect(page.getByText("1 已准备")).toBeVisible({ timeout: 15_000 });

  await contextB.close();
});

test("room chat propagates through the independent room_chat stream", async ({
  page,
  browser,
}) => {
  test.setTimeout(120_000);
  await trackRoomWebSockets(page);

  await registerViaUi(page, "聊天房主");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;

  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteCode = page.locator("code").filter({ hasText: "/invite/" });
  await expect(inviteCode).toHaveCount(1);
  const inviteURL = (await inviteCode.textContent())!.trim();

  const contextB = await browser.newContext();
  const pageB = await contextB.newPage();
  await trackRoomWebSockets(pageB);
  await registerViaUi(pageB, "聊天玩家");
  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));

  // Waiting for B to appear through room events also proves both pages have an
  // open authorized connection before the independent chat stream is tested.
  await expect(
    page.getByRole("main").getByText("聊天玩家", { exact: true }),
  ).toBeVisible({ timeout: 15_000 });
  await expect
    .poll(() => openRealtimeSockets(pageB), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);

  await pageB.getByLabel("聊天消息").fill("实时广播你好");
  await pageB.getByRole("button", { name: "发送消息" }).click();

  // Messages polling is disabled while room realtime is open, so the host UI
  // rendering the message proves R14 -> MySQL commit -> Redis -> room_chat WS.
  await expect(
    page.getByRole("main").getByText("实时广播你好", { exact: true }),
  ).toBeVisible({ timeout: 15_000 });
  await expect(
    page.getByRole("main").getByText("#1", { exact: true }),
  ).toBeVisible();
  await expect(
    pageB.getByRole("main").getByText("实时广播你好", { exact: true }),
  ).toBeVisible();

  await contextB.close();
});
