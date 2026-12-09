import { afterEach, describe, expect, it, vi } from "vitest";

import { request } from "./http";

function getHeaders(callIndex = 0): Record<string, string> {
  const fetchMock = vi.mocked(fetch);
  const init = fetchMock.mock.calls[callIndex]?.[1];
  return (init?.headers ?? {}) as Record<string, string>;
}

describe("request", () => {
  afterEach(() => {
    document.cookie = "mv_session_csrf=; Max-Age=0; Path=/";
    vi.unstubAllGlobals();
  });

  it("adds CSRF and idempotency headers to write requests", async () => {
    document.cookie = "mv_session_csrf=csrf-value; Path=/";
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ data: { ok: true } }), {
          headers: { "Content-Type": "application/json" },
          status: 200,
        }),
      ),
    );

    await request<{ ok: boolean }>("/rooms", {
      body: {},
      method: "POST",
    });

    const headers = getHeaders();
    expect(headers["X-CSRF-Token"]).toBe("csrf-value");
    expect(headers["Idempotency-Key"]).toMatch(/^[0-9A-HJKMNP-TV-Z]{26}$/);
  });

  it("does not add write-only headers to GET requests", async () => {
    document.cookie = "mv_session_csrf=csrf-value; Path=/";
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ data: [] }), {
          headers: { "Content-Type": "application/json" },
          status: 200,
        }),
      ),
    );

    await request("/rooms");

    const headers = getHeaders();
    expect(headers).not.toHaveProperty("X-CSRF-Token");
    expect(headers).not.toHaveProperty("Idempotency-Key");
  });

  it("throws a typed error for a server error envelope", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            error: {
              code: "NOT_ROOM_MEMBER",
              message: "Join the room first.",
              retryable: false,
            },
          }),
          {
            headers: { "Content-Type": "application/json" },
            status: 403,
          },
        ),
      ),
    );

    await expect(request("/rooms/room-id")).rejects.toMatchObject({
      code: "NOT_ROOM_MEMBER",
      retryable: false,
    });
  });
});
