import { describe, expect, it } from "vitest";

import { createUlid } from "./ulid";

describe("createUlid", () => {
  it("creates a 26-character Crockford base32 identifier", () => {
    const value = createUlid(1_700_000_000_000, new Uint8Array(10).fill(255));

    expect(value).toHaveLength(26);
    expect(value).toMatch(/^[0-9A-HJKMNP-TV-Z]{26}$/);
  });

  it("encodes the timestamp prefix deterministically", () => {
    const value = createUlid(0, new Uint8Array(10));

    expect(value).toBe("00000000000000000000000000");
  });

  it("rejects malformed random input", () => {
    expect(() => createUlid(0, new Uint8Array(9))).toThrow(RangeError);
    expect(() => createUlid(-1, new Uint8Array(10))).toThrow(RangeError);
  });
});
