import { expect, test } from "@playwright/test";
import {
  closeRoom,
  createInvitation,
  expireInvitation,
  createRoom,
  csrfToken,
  joinRoom,
  listScripts,
  registerUser,
  resolveInvitation,
  setReady,
  startGame,
} from "./helpers";

function originFromTest(): string {
  const baseURL = test.info().project.use.baseURL;
  if (!baseURL) {
    throw new Error("Playwright baseURL is not configured.");
  }
  return new URL(baseURL).origin;
}

test("invitation expiry, max uses and read-only resolve behave correctly", async ({ browser }) => {
  const origin = originFromTest();
  const hostContext = await browser.newContext();
  const host = await registerUser(hostContext.request, origin, "E2EHost");
  const csrf = await csrfToken(hostContext);
  const scripts = await listScripts(hostContext.request, origin);
  const room = await createRoom(hostContext.request, origin, csrf, scripts[0]!.script_version_id, "E2E Invitation Limits Room", { maxPlayers: 2, visibility: "private" });

  const singleUse = await createInvitation(hostContext.request, origin, csrf, room.id, { maxUses: 1 });
  await expect(resolveInvitation(hostContext.request, origin, singleUse.invitation_token)).resolves.toEqual({ status: 200, joinable: true });
  await expect(resolveInvitation(hostContext.request, origin, singleUse.invitation_token)).resolves.toEqual({ status: 200, joinable: true });

  const playerContext = await browser.newContext();
  const player = await registerUser(playerContext.request, origin, "E2EPlayer");
  const playerCsrf = await csrfToken(playerContext);
  await joinRoom(playerContext.request, origin, playerCsrf, room.id, { invitationToken: singleUse.invitation_token });
  await expect(resolveInvitation(playerContext.request, origin, singleUse.invitation_token)).resolves.toEqual({ status: 410, code: "INVITATION_INVALID" });
  await playerContext.close();

  const expiring = await createInvitation(hostContext.request, origin, csrf, room.id, { expiresIn: 60 });
  expireInvitation(expiring.invitation_token);
  await expect(resolveInvitation(hostContext.request, origin, expiring.invitation_token)).resolves.toEqual({ status: 410, code: "INVITATION_EXPIRED" });
  await hostContext.close();
});

test("room state, capacity, repeat join and invitee allowlist are enforced", async ({ browser }) => {
  const origin = originFromTest();
  const hostContext = await browser.newContext();
  const host = await registerUser(hostContext.request, origin, "E2EHost");
  const hostCsrf = await csrfToken(hostContext);
  const scripts = await listScripts(hostContext.request, origin);

  const fullRoom = await createRoom(hostContext.request, origin, hostCsrf, scripts[0]!.script_version_id, "E2E Full Room", { maxPlayers: 2, visibility: "private" });
  const fullInvite = await createInvitation(hostContext.request, origin, hostCsrf, fullRoom.id);
  const playerContext = await browser.newContext();
  const player = await registerUser(playerContext.request, origin, "E2EPlayer");
  const playerCsrf = await csrfToken(playerContext);
  await joinRoom(playerContext.request, origin, playerCsrf, fullRoom.id, { invitationToken: fullInvite.invitation_token });
  await expect(resolveInvitation(hostContext.request, origin, fullInvite.invitation_token)).resolves.toEqual({ status: 409, code: "ROOM_FULL" });
  await joinRoom(playerContext.request, origin, playerCsrf, fullRoom.id, { invitationToken: fullInvite.invitation_token });

  const startedRoom = await createRoom(hostContext.request, origin, hostCsrf, scripts[0]!.script_version_id, "E2E Started Room", { maxPlayers: 2, visibility: "private" });
  const startedInvite = await createInvitation(hostContext.request, origin, hostCsrf, startedRoom.id);
  const startedJoin = await joinRoom(playerContext.request, origin, playerCsrf, startedRoom.id, { invitationToken: startedInvite.invitation_token });
  const playerReady = await setReady(playerContext.request, origin, playerCsrf, startedRoom.id, startedJoin.roomEventSeq);
  const hostReady = await setReady(hostContext.request, origin, hostCsrf, startedRoom.id, playerReady.roomEventSeq);
  await startGame(hostContext.request, origin, hostCsrf, startedRoom.id, scripts[0]!.script_version_id, hostReady.roomEventSeq);
  await expect(resolveInvitation(hostContext.request, origin, startedInvite.invitation_token)).resolves.toEqual({ status: 409, code: "ROOM_NOT_WAITING" });

  const closedRoom = await createRoom(hostContext.request, origin, hostCsrf, scripts[0]!.script_version_id, "E2E Closed Room", { maxPlayers: 2, visibility: "private" });
  const closedInvite = await createInvitation(hostContext.request, origin, hostCsrf, closedRoom.id);
  await closeRoom(hostContext.request, origin, hostCsrf, closedRoom.id, 1);
  await expect(resolveInvitation(hostContext.request, origin, closedInvite.invitation_token)).resolves.toEqual({ status: 409, code: "ROOM_CLOSED" });

  const allowRoom = await createRoom(hostContext.request, origin, hostCsrf, scripts[0]!.script_version_id, "E2E Allowlist Room", { maxPlayers: 2, visibility: "private" });
  const allowInvite = await createInvitation(hostContext.request, origin, hostCsrf, allowRoom.id, { inviteeUserIDs: [player.userID] });
  const outsiderContext = await browser.newContext();
  const outsider = await registerUser(outsiderContext.request, origin, "E2EOutsider");
  void outsider;
  await expect(resolveInvitation(outsiderContext.request, origin, allowInvite.invitation_token)).resolves.toEqual({ status: 410, code: "INVITATION_INVALID" });
  await outsiderContext.close();

  await hostContext.close();
});

test("host and invited player can complete the REST waiting-room flow", async ({ browser }) => {
  const origin = originFromTest();
  const hostContext = await browser.newContext();
  const host = await registerUser(hostContext.request, origin, "E2EHost");
  const hostCsrf = await csrfToken(hostContext);
  const scripts = await listScripts(hostContext.request, origin);
  const room = await createRoom(hostContext.request, origin, hostCsrf, scripts[0]!.script_version_id, "E2E Two Player Room", { maxPlayers: 2 });
  const invitation = await createInvitation(hostContext.request, origin, hostCsrf, room.id);

  const playerContext = await browser.newContext();
  const player = await registerUser(playerContext.request, origin, "E2EPlayer");
  const playerCsrf = await csrfToken(playerContext);
  const joinResult = await joinRoom(playerContext.request, origin, playerCsrf, room.id, { invitationToken: invitation.invitation_token });
  const hostReady = await setReady(hostContext.request, origin, hostCsrf, room.id, joinResult.roomEventSeq);
  const playerReady = await setReady(playerContext.request, origin, playerCsrf, room.id, hostReady.roomEventSeq);
  expect(playerReady.canStart).toBe(true);
  await startGame(hostContext.request, origin, hostCsrf, room.id, scripts[0]!.script_version_id, playerReady.roomEventSeq);

  await playerContext.close();
  await hostContext.close();
});

