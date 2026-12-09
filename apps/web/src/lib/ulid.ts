const CROCKFORD_BASE32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

function encodeTime(timestamp: number): string {
  let remaining = BigInt(timestamp);
  const output = Array<string>(10).fill("0");

  for (let index = output.length - 1; index >= 0; index -= 1) {
    output[index] = CROCKFORD_BASE32[Number(remaining % 32n)] ?? "0";
    remaining /= 32n;
  }

  return output.join("");
}

function encodeRandom(bytes: Uint8Array): string {
  let buffer = 0n;
  for (const byte of bytes) {
    buffer = (buffer << 8n) | BigInt(byte);
  }

  const output = Array<string>(16).fill("0");
  for (let index = output.length - 1; index >= 0; index -= 1) {
    output[index] = CROCKFORD_BASE32[Number(buffer % 32n)] ?? "0";
    buffer /= 32n;
  }
  return output.join("");
}

export function createUlid(
  timestamp = Date.now(),
  randomBytes: Uint8Array = crypto.getRandomValues(new Uint8Array(10)),
): string {
  if (!Number.isSafeInteger(timestamp) || timestamp < 0) {
    throw new RangeError("ULID timestamp must be a non-negative safe integer.");
  }
  if (randomBytes.length !== 10) {
    throw new RangeError("ULID generation requires exactly 10 random bytes.");
  }
  return `${encodeTime(timestamp)}${encodeRandom(randomBytes)}`;
}
