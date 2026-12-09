import { execFileSync } from "node:child_process";

import type { APIRequestContext, APIResponse, BrowserContext } from "@playwright/test";

export interface TestUser {
  email: string;
  password: string;
  userID: string;
}

export interface ScriptCatalogItem {
  script_id: string;
  script_version_id: string;
  title: string;
  min_players: number;
  max_players: number;
}

export interface Room {
  id: string;
  script_version_id: string;
}

export interface Invitation {
  invitation_token: string;
  share_url: string;
  expires_at: string;
  max_uses: number;
}

function randomSuffix(): string {
  return crypto.randomUUID().replaceAll("-", "").slice(0, 16).toLowerCase();
}

export function uniqueEmail(prefix: string): string {
  return `${prefix}-${randomSuffix()}@example.com`;
}

async function assertOk(response: { ok: () => boolean; status: () => number; text: () => Promise<string> }, label: string): Promise<void> {
  if (!response.ok()) {
    const body = await response.text();
    throw new Error(`${label} failed with HTTP ${response.status()}: ${body}`);
  }
}

export async function registerUser(
  request: APIRequestContext,
  origin: string,
  nickname: string,
): Promise<TestUser> {
  const email = uniqueEmail("e2e");
  const password = "correct-password";
  const response = await request.post("/api/v1/auth/register", {
    headers: { Origin: origin, "Idempotency-Key": idempotencyKey() },
    data: {
      provider: "email",
      identifier: email,
      password,
      nickname,
      terms_version: "2026-11",
      privacy_version: "2026-11",
    },
  });
  assertOk(response, `register ${nickname}`);
  const payload = (await response.json()) as { data: { user: { id: string } } };
  return { email, password, userID: payload.data.user.id };
}

export async function loginUser(
  request: APIRequestContext,
  origin: string,
  user: Pick<TestUser, "email" | "password">,
): Promise<void> {
  const response = await request.post("/api/v1/auth/login", {
    headers: { Origin: origin, "Idempotency-Key": idempotencyKey() },
    data: {
      provider: "email",
      identifier: user.email,
      password: user.password,
    },
  });
  assertOk(response, `login ${user.email}`);
}

export async function csrfToken(context: BrowserContext): Promise<string> {
  const cookie = await context.cookies();
  const value = cookie.find((item) => item.name === "mv_session_csrf")?.value;
  if (!value) {
    throw new Error("CSRF cookie was not issued.");
  }
  return value;
}

function idempotencyKey(): string {
  return crypto.randomUUID();
}

async function post(
  request: APIRequestContext,
  origin: string,
  path: string,
  body: unknown,
  csrf: string,
): Promise<APIResponse> {
  return request.post(path, {
    headers: {
      Origin: origin,
      "Idempotency-Key": idempotencyKey(),
      "X-CSRF-Token": csrf,
      "Content-Type": "application/json",
    },
    data: body,
  });
}

export async function listScripts(request: APIRequestContext, origin: string): Promise<ScriptCatalogItem[]> {
  const response = await request.get("/api/v1/scripts?game_type=script_murder&limit=20", {
    headers: { Origin: origin },
  });
  assertOk(response, "list scripts");
  const payload = (await response.json()) as { data: { items: ScriptCatalogItem[] } };
  return payload.data.items;
}

export async function createRoom(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  scriptVersionID: string,
  title: string,
  options: { maxPlayers?: number; password?: string; visibility?: "public" | "private" | "password" } = {},
): Promise<Room> {
  const response = await post(request, origin, "/api/v1/rooms", {
    script_version_id: scriptVersionID,
    game_type: "script_murder",
    title,
    visibility: options.visibility ?? "public",
    ...(options.password ? { password: options.password } : {}),
    capacity: { min: 2, max: options.maxPlayers ?? 2 },
    mode_config: {},
    privacy_confirmed: true,
  }, csrf);
  assertOk(response, "create room");
  const payload = (await response.json()) as { data: { room: Room } };
  return payload.data.room;
}

export async function createInvitation(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
  input: { maxUses?: number; expiresIn?: number; inviteeUserIDs?: string[] } = {},
): Promise<Invitation> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/invitations`, {
    ...(input.maxUses ? { max_uses: input.maxUses } : {}),
    ...(input.expiresIn ? { expires_in_seconds: input.expiresIn } : {}),
    ...(input.inviteeUserIDs ? { invitee_user_ids: input.inviteeUserIDs } : {}),
  }, csrf);
  assertOk(response, "create invitation");
  const payload = (await response.json()) as { data: Invitation };
  return payload.data;
}

export async function revokeInvitation(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
): Promise<void> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/invitations/revoke`, JSON.stringify({}), csrf);
  assertOk(response, "revoke invitation");
}

export async function joinRoom(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
  input: { invitationToken?: string; password?: string } = {},
): Promise<{ roomEventSeq: number }> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/join`, {
    ...(input.invitationToken ? { invitation_token: input.invitationToken } : {}),
    ...(input.password ? { password: input.password } : {}),
  }, csrf);
  assertOk(response, "join room");
  const payload = (await response.json()) as { data: { room_event_seq: number } };
  return { roomEventSeq: payload.data.room_event_seq };
}

export async function setReady(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
  expectedSeq: number,
): Promise<{ canStart: boolean; roomEventSeq: number }> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/ready`, {
    ready: true,
    expected_room_event_seq: expectedSeq,
  }, csrf);
  assertOk(response, "set ready");
  const payload = (await response.json()) as { data: { can_start: boolean; room_event_seq: number } };
  return { canStart: payload.data.can_start, roomEventSeq: payload.data.room_event_seq };
}

export async function startGame(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
  scriptVersionID: string,
  expectedSeq: number,
): Promise<void> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/start`, {
    expected_room_event_seq: expectedSeq,
    content_version_id: scriptVersionID,
    rules_ack: true,
  }, csrf);
  assertOk(response, "start game");
}

export async function leaveRoom(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
  expectedSeq: number,
): Promise<void> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/leave`, {
    expected_room_event_seq: expectedSeq,
  }, csrf);
  assertOk(response, "leave room");
}

export async function closeRoom(
  request: APIRequestContext,
  origin: string,
  csrf: string,
  roomID: string,
  expectedSeq: number,
): Promise<void> {
  const response = await post(request, origin, `/api/v1/rooms/${roomID}/host-actions`, {
    action: "close",
    reason: "e2e_cleanup",
    expected_room_event_seq: expectedSeq,
  }, csrf);
  assertOk(response, "close room");
}

export function expireInvitation(token: string): void {
  const dsn = process.env.MYSQL_TEST_DSN;
  const mysqlCLI = process.env.MYSQL_CLI;
  if (!dsn || !mysqlCLI) {
    throw new Error("MYSQL_TEST_DSN and MYSQL_CLI are required to construct an expired invitation.");
  }
  const invitationID = token.split(":")[0];
  if (!/^[0-9A-HJKMNP-TV-Z]{26}$/.test(invitationID)) {
    throw new Error("Invalid invitation token id.");
  }
  const match = /^([^:@]+)(?::([^@]*))?@tcp\(([^:)]+):(\d+)\)\/([^?]+)/.exec(dsn);
  if (!match) {
    throw new Error("MYSQL_TEST_DSN must use user[:password]@tcp(host:port)/database.");
  }
  const [, user, password = "", host, port, database] = match;
  execFileSync(mysqlCLI, [
    "--batch",
    "--skip-column-names",
    "--host", host,
    "--port", port,
    "--user", user,
    "--database", database,
    "-e", `UPDATE invitation_tokens SET expires_at = UTC_TIMESTAMP(3) - INTERVAL 1 SECOND, updated_at = UTC_TIMESTAMP(3) WHERE id = '${invitationID}'`,
  ], {
    env: { ...process.env, MYSQL_PWD: password },
    stdio: "pipe",
  });
}

export async function resolveInvitation(
  request: APIRequestContext,
  origin: string,
  token: string,
): Promise<{ status: number; code?: string; joinable?: boolean }> {
  const response = await request.post("/api/v1/invitations/resolve", {
    headers: { Origin: origin, "Idempotency-Key": idempotencyKey() },
    data: { invitation_token: token },
  });
  if (response.ok()) {
    const payload = (await response.json()) as { data: { joinable: boolean } };
    return { status: response.status(), joinable: payload.data.joinable };
  }
  const payload = (await response.json()) as { error?: { code?: string } };
  return { status: response.status(), code: payload.error?.code };
}





