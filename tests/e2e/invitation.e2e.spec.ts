import { expect, test, type Page } from "@playwright/test";
import {
  createInvitation,
  createRoom,
  csrfToken,
  listScripts,
  registerUser,
} from "./helpers";

function originOf(page: Page): string {
  const baseURL = test.info().project.use.baseURL;
  if (!baseURL) {
    throw new Error("Playwright baseURL is not configured.");
  }
  return new URL(baseURL).origin;
}

async function registerViaUi(page: Page, nickname: string): Promise<void> {
  await page.goto("/login");
  await page.getByRole("button", { name: "注册" }).click();
  const email = `e2e-${crypto.randomUUID().replaceAll("-", "").slice(0, 16)}@example.com`;
  await page.getByLabel("玩家昵称").fill(nickname);
  await page.getByLabel("邮箱").fill(email);
  await page.getByLabel("密码").fill("correct-password");
  await page.getByRole("checkbox", { name: /我同意服务条款/ }).check();
  await page.getByRole("button", { name: "创建账号并进入" }).click();
}

test("host creates, copies and shares an invitation while non-host controls stay hidden", async ({ page, browser }) => {
  const origin = originOf(page);
  const host = await registerUser(page.request, origin, "E2EHost");
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "找到案件，召集玩家。" })).toBeVisible();

  await page.getByRole("article").getByRole("button", { name: "创建房间" }).first().click();
  await expect(page).toHaveURL(/\/rooms\/[0-9A-HJKMNP-TV-Z]{26}$/);
  const roomURL = page.url();
  const roomID = roomURL.split("/").at(-1)!;

  await page.getByRole("button", { name: "生成邀请链接" }).click();
  const invitationCode = page.locator("code").filter({ hasText: "/invite/" });
  await expect(invitationCode).toHaveCount(1);
  const invitationURL = (await invitationCode.textContent())!.trim();
  expect(invitationURL).toContain("/invite/");
  await expect(page.getByText("最多 10 次使用")).toBeVisible();

  const copyButton = page.getByRole("button", { name: "复制邀请链接" });
  const beforeCopy = await copyButton.innerHTML();
  await copyButton.click();
  await expect.poll(async () => copyButton.innerHTML()).not.toBe(beforeCopy);

  const nonHostContext = await browser.newContext();
  await registerUser(nonHostContext.request, origin, "E2EPlayer");
  const nonHostPage = await nonHostContext.newPage();
  await nonHostPage.goto(roomURL);
  await nonHostPage.getByRole("button", { name: "加入房间" }).click();
  await expect(nonHostPage.getByRole("heading", { name: "房间成员" })).toBeVisible();
  await expect(nonHostPage.getByRole("button", { name: "生成邀请链接" })).toHaveCount(0);
  await expect(nonHostPage.getByRole("button", { name: "撤销当前邀请" })).toHaveCount(0);

  await nonHostContext.close();
  void host;
  void roomID;
});

test("anonymous invitee can log in and return to the invitation", async ({ page, browser }) => {
  const origin = originOf(page);
  const hostContext = await browser.newContext();
  const host = await registerUser(hostContext.request, origin, "E2EHost");
  const csrf = await csrfToken(hostContext);
  const scripts = await listScripts(hostContext.request, origin);
  const room = await createRoom(hostContext.request, origin, csrf, scripts[0]!.script_version_id, "E2E Invitation Return Room", { visibility: "private" });
  const invitation = await createInvitation(hostContext.request, origin, csrf, room.id);
  await hostContext.close();

  const inviteURL = `/invite/${invitation.invitation_token}`;
  await page.goto(inviteURL);
  await expect(page.getByText("剧本")).toBeVisible();
  const loginCTA = page.getByRole("button", { name: "登录或注册后加入" });
  await expect(loginCTA).toBeVisible();
  await loginCTA.click();

  await registerViaUi(page, "E2EInvitedPlayer");
  await expect(page).toHaveURL(new RegExp(`/invite/${invitation.invitation_token}`));
  await expect(page.getByRole("heading", { name: "E2E Invitation Return Room" })).toBeVisible();
  await page.getByRole("button", { name: "确认加入" }).click();
  await expect(page).toHaveURL(new RegExp(`/rooms/${room.id}`));
  await expect(page.getByRole("heading", { name: "房间成员" })).toBeVisible();
});

test("password room invitation requires the correct password", async ({ page, browser }) => {
  const origin = originOf(page);
  const hostContext = await browser.newContext();
  const host = await registerUser(hostContext.request, origin, "E2EHost");
  const csrf = await csrfToken(hostContext);
  const scripts = await listScripts(hostContext.request, origin);
  const room = await createRoom(hostContext.request, origin, csrf, scripts[0]!.script_version_id, "E2E Password Room", { visibility: "password", password: "room-password" });
  const invitation = await createInvitation(hostContext.request, origin, csrf, room.id);
  await hostContext.close();

  const playerContext = await browser.newContext();
  await registerUser(playerContext.request, origin, "E2EPasswordPlayer");
  const playerPage = await playerContext.newPage();
  await playerPage.goto(`/invite/${invitation.invitation_token}`);
  const passwordInput = playerPage.locator("#invite-password");
  await expect(passwordInput).toBeVisible();

  await passwordInput.fill("wrong-password");
  await playerPage.getByRole("button", { name: "确认加入" }).click();
  await expect(playerPage.getByRole("alert")).toBeVisible();
  await expect(playerPage).not.toHaveURL(new RegExp(`/rooms/${room.id}`));

  await passwordInput.fill("room-password");
  await playerPage.getByRole("button", { name: "确认加入" }).click();
  await expect(playerPage).toHaveURL(new RegExp(`/rooms/${room.id}`));
  await playerContext.close();
});

test("revoked invitation cannot be joined or reused", async ({ page, browser }) => {
  const origin = originOf(page);
  const hostContext = await browser.newContext();
  const host = await registerUser(hostContext.request, origin, "E2EHost");
  const csrf = await csrfToken(hostContext);
  const scripts = await listScripts(hostContext.request, origin);
  const room = await createRoom(hostContext.request, origin, csrf, scripts[0]!.script_version_id, "E2E Revoked Invitation Room", { visibility: "private" });
  const invitation = await createInvitation(hostContext.request, origin, csrf, room.id);
  const hostPage = await hostContext.newPage();
  await hostPage.goto(`/rooms/${room.id}`);
  await hostPage.getByRole("button", { name: "生成邀请链接" }).click();
  await expect(hostPage.getByRole("button", { name: "撤销当前邀请" })).toBeVisible();
  await hostPage.getByRole("button", { name: "撤销当前邀请" }).click();
  await expect(hostPage.getByRole("button", { name: "生成邀请链接" })).toBeVisible();
  await hostPage.close();
  await hostContext.close();

  const playerContext = await browser.newContext();
  await registerUser(playerContext.request, origin, "E2ERevokePlayer");
  const playerPage = await playerContext.newPage();
  await playerPage.goto(`/invite/${invitation.invitation_token}`);
  await expect(playerPage.getByText("邀请无效，或你没有被授权使用该邀请。")).toBeVisible();

  const replay = await playerContext.request.post("/api/v1/invitations/resolve", {
    headers: { Origin: origin },
    data: { invitation_token: invitation.invitation_token },
  });
  expect(replay.status()).toBe(410);
  await playerContext.close();
});



