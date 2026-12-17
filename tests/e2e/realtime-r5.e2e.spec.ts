import { expect, test, type Page } from "@playwright/test";

interface RealtimeSocketMetadata {
  url: string;
  readyState: number;
}

interface RealtimeState {
  sockets: RealtimeSocketMetadata[];
  messages: string[];
  eventIDs: string[];
  revoked: boolean;
  gapInjected: boolean;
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

async function installRealtimeProbe(
  page: Page,
  injectGap: boolean,
): Promise<void> {
  await page.addInitScript((shouldInjectGap: boolean) => {
    const globalWindow = window as typeof window & {
      __mvRealtime?: RealtimeState;
    };
    globalWindow.__mvRealtime = {
      sockets: [],
      messages: [],
      eventIDs: [],
      revoked: false,
      gapInjected: false,
    };
    const NativeWebSocket = window.WebSocket;

    class ProbedWebSocket extends NativeWebSocket {
      constructor(url: string | URL, protocols?: string | string[]) {
        super(url, protocols);
        const socketMetadata = {
          url: String(url),
          readyState: WebSocket.CONNECTING,
        };
        globalWindow.__mvRealtime?.sockets.push(socketMetadata);
        super.addEventListener("open", () => {
          socketMetadata.readyState = WebSocket.OPEN;
        });
        super.addEventListener("close", () => {
          socketMetadata.readyState = WebSocket.CLOSED;
        });
      }

      override addEventListener(
        type: string,
        listener: EventListenerOrEventListenerObject | null,
        options?: boolean | AddEventListenerOptions,
      ): void {
        if (type !== "message" || !listener) {
          super.addEventListener(type, listener, options);
          return;
        }

        const wrappedListener = (event: Event): void => {
          const state = globalWindow.__mvRealtime;
          let messageEvent = event as MessageEvent<string>;
          try {
            const envelope = JSON.parse(messageEvent.data) as {
              event_type?: string;
              event_id?: string;
              seq?: number;
            };
            if (envelope.event_type) {
              state.messages.push(envelope.event_type);
              if (envelope.event_id) {
                state.eventIDs.push(
                  `${envelope.event_type}:${envelope.event_id}`,
                );
              }
            }
            if (envelope.event_type === "session.revoked") {
              state.revoked = true;
            }
            if (
              shouldInjectGap &&
              !state.gapInjected &&
              envelope.event_type === "room.member_joined" &&
              typeof envelope.seq === "number"
            ) {
              state.gapInjected = true;
              envelope.seq += 1;
              messageEvent = new MessageEvent("message", {
                data: JSON.stringify(envelope),
              });
            }
          } catch {
            // Non-JSON control traffic passes through unchanged.
          }
          (listener as EventListener).call(this, messageEvent);
        };

        super.addEventListener("message", wrappedListener, options);
      }
    }

    window.WebSocket = ProbedWebSocket as typeof WebSocket;
  }, injectGap);
}

function realtimeState(page: Page): Promise<RealtimeState | undefined> {
  return page.evaluate(
    () =>
      (window as typeof window & { __mvRealtime?: RealtimeState }).__mvRealtime,
  );
}

function openSocketCount(page: Page): Promise<number> {
  return page.evaluate(
    () =>
      (
        window as typeof window & { __mvRealtime?: RealtimeState }
      ).__mvRealtime?.sockets.filter(
        (socket) =>
          socket.url.includes("/ws/v1") && socket.readyState === WebSocket.OPEN,
      ).length ?? 0,
  );
}

function routeToSecondRuntime(page: Page): void {
  void page.route("**/api/v1/realtime/tickets", async (route) => {
    const response = await route.fetch();
    const payload = (await response.json()) as {
      data?: { ws_url?: string };
    };
    if (payload.data?.ws_url) {
      payload.data.ws_url = "ws://127.0.0.1:8082/ws/v1";
    }
    await route.fulfill({ response, json: payload });
  });
}

test("realtime room events cross two independent runtime instances", async ({
  page,
  browser,
}) => {
  test.setTimeout(120_000);
  await installRealtimeProbe(page, false);
  routeToSecondRuntime(page);

  await registerViaUi(page, "跨实例房主");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;
  await expect
    .poll(() => openSocketCount(page), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);
  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteURL = (await page
    .locator("code")
    .filter({ hasText: "/invite/" })
    .textContent())!.trim();

  const pageB = await browser.newContext().then((context) => context.newPage());
  await installRealtimeProbe(pageB, false);
  await registerViaUi(pageB, "跨实例玩家");
  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));
  await expect
    .poll(() => openSocketCount(pageB), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);

  await expect(
    page.getByRole("main").getByText("跨实例玩家", { exact: true }),
  ).toBeVisible({
    timeout: 20_000,
  });
  const state = await realtimeState(page);
  expect(state?.gapInjected).toBe(false);

  await pageB.close();
});
test("realtime gap injection triggers an authoritative room resync", async ({
  page,
  browser,
}) => {
  test.setTimeout(120_000);
  await installRealtimeProbe(page, true);

  await registerViaUi(page, "缺口房主");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;
  await expect
    .poll(() => openSocketCount(page), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);
  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteURL = (await page
    .locator("code")
    .filter({ hasText: "/invite/" })
    .textContent())!.trim();

  const pageB = await browser.newContext().then((context) => context.newPage());
  await installRealtimeProbe(pageB, false);
  await registerViaUi(pageB, "缺口玩家");
  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));

  await expect(
    page.getByRole("main").getByText("缺口玩家", { exact: true }),
  ).toBeVisible({
    timeout: 20_000,
  });
  const state = await realtimeState(page);
  expect(state?.gapInjected).toBe(true);

  await pageB.close();
});
test("realtime session revocation closes the socket without retry", async ({
  page,
}) => {
  test.setTimeout(90_000);
  await installRealtimeProbe(page, false);

  await registerViaUi(page, "撤销用户");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  await expect
    .poll(() => openSocketCount(page), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);

  const csrfToken = (await page.context().cookies()).find(
    (cookie) => cookie.name === "mv_session_csrf",
  )?.value;
  expect(csrfToken).toBeTruthy();

  await page.evaluate(async (token) => {
    const response = await fetch("/api/v1/auth/logout", {
      method: "POST",
      credentials: "include",
      headers: {
        "Content-Type": "application/json",
        "Idempotency-Key": crypto.randomUUID(),
        "X-CSRF-Token": token,
      },
      body: "{}",
    });
    if (!response.ok) {
      throw new Error(`logout failed with HTTP ${response.status}`);
    }
  }, csrfToken!);

  await page.waitForFunction(
    () => {
      const state = (window as typeof window & { __mvRealtime?: RealtimeState })
        .__mvRealtime;
      return Boolean(
        state?.revoked &&
        state.sockets.some(
          (socket) =>
            socket.url.includes("/ws/v1") &&
            socket.readyState === WebSocket.CLOSED,
        ),
      );
    },
    undefined,
    { timeout: 15_000 },
  );
  await page.waitForTimeout(3_000);

  const state = await realtimeState(page);
  expect(state?.revoked).toBe(true);
  expect(
    state?.sockets
      .filter((socket) => socket.url.includes("/ws/v1"))
      .every((socket) => socket.readyState === WebSocket.CLOSED),
  ).toBe(true);
});

test("realtime permission compensation keeps private clues viewer scoped", async ({
  page,
  browser,
}) => {
  test.setTimeout(180_000);

  await installRealtimeProbe(page, false);
  await registerViaUi(page, "权限房主");
  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomID = page.url().split("/").at(-1)!;
  await expect
    .poll(() => openSocketCount(page), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(1);

  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const inviteURL = (await page
    .locator("code")
    .filter({ hasText: "/invite/" })
    .textContent())!.trim();
  const pageB = await browser.newContext().then((context) => context.newPage());
  await installRealtimeProbe(pageB, false);
  await registerViaUi(pageB, "权限玩家");
  await pageB.goto(inviteURL);
  await pageB.getByRole("button", { name: "确认加入" }).click();
  await expect(pageB).toHaveURL(new RegExp(`/rooms/${roomID}$`));

  await expect(
    page.getByRole("main").getByText("权限玩家", { exact: true }),
  ).toBeVisible({ timeout: 20_000 });
  await expect(
    pageB.getByRole("main").getByText("权限房主", { exact: true }),
  ).toBeVisible({ timeout: 20_000 });

  await pageB.getByRole("button", { name: "我已准备" }).click();
  await expect(pageB.getByRole("button", { name: "取消准备" })).toBeVisible();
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
  await page.getByRole("button", { name: "进入下一阶段" }).click();
  await expect(page.getByRole("heading", { name: "雾港搜证" })).toBeVisible({
    timeout: 15_000,
  });
  await expect(pageB.getByRole("heading", { name: "雾港搜证" })).toBeVisible({
    timeout: 15_000,
  });

  await page
    .getByRole("article")
    .filter({ hasText: "船长室抽屉" })
    .getByRole("button", { name: "搜查" })
    .click();
  await expect(page.getByText("被撕掉的船票")).toBeVisible({ timeout: 15_000 });
  await expect
    .poll(
      () =>
        realtimeState(page).then((state) =>
          state?.messages.includes("game.clue_found"),
        ),
      { timeout: 15_000 },
    )
    .toBe(true);
  await expect(pageB.getByText("被撕掉的船票")).toHaveCount(0);

  const outsiderContext = await browser.newContext();
  const outsiderRegister = await outsiderContext.request.post(
    "/api/v1/auth/register",
    {
      headers: {
        Origin: test.info().project.use.baseURL!,
        "Idempotency-Key": crypto.randomUUID(),
        "Content-Type": "application/json",
      },
      data: {
        provider: "email",
        identifier: `e2e-${crypto.randomUUID().replaceAll("-", "").slice(0, 16)}@example.com`,
        password: "correct-password",
        nickname: "权限局外人",
        terms_version: "2026-11",
        privacy_version: "2026-11",
      },
    },
  );
  expect(outsiderRegister.ok()).toBe(true);
  const outsiderTicket = await outsiderContext.request.post(
    "/api/v1/realtime/tickets",
    {
      headers: {
        Origin: test.info().project.use.baseURL!,
        "Idempotency-Key": crypto.randomUUID(),
        "Content-Type": "application/json",
      },
      data: { room_id: roomID, protocol_version: "mvws.v1" },
    },
  );
  expect(outsiderTicket.status()).toBe(403);
  await outsiderContext.close();

  await pageB.reload();
  await expect(pageB.getByRole("heading", { name: "雾港搜证" })).toBeVisible({
    timeout: 15_000,
  });
  await expect(pageB.getByText("被撕掉的船票")).toHaveCount(0);
  await pageB
    .getByRole("article")
    .filter({ hasText: "码头记录柜" })
    .getByRole("button", { name: "搜查" })
    .click();
  await expect(pageB.getByText("装卸记录残页")).toBeVisible({
    timeout: 15_000,
  });

  const stateA = await realtimeState(page);
  const stateB = await realtimeState(pageB);
  expect(stateA?.messages).toContain("game.clue_found");
  const clueEvents = (state: RealtimeState | undefined) =>
    (state?.messages ?? [])
      .map((eventType, index) => `${eventType}:${state?.eventIDs[index] ?? ""}`)
      .filter((message) => message.startsWith("game.clue_found:"));
  expect(clueEvents(stateA)).toHaveLength(1);
  expect(clueEvents(stateB)).toHaveLength(1);
  expect(clueEvents(stateB)[0]).not.toEqual(clueEvents(stateA)[0]);
  expect(stateB?.messages).not.toContain("room.member_joined");

  await pageB.close();
});
