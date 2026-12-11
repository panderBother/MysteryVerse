export type SequenceAcceptResult = "accepted" | "duplicate" | "stale" | "gap";

interface EventSequencerOptions {
  eventIdCapacity?: number;
}

/**
 * Tracks a single realtime stream's server-assigned sequence. Event IDs are
 * deduplicated over a bounded window, while sequence ordering detects gaps
 * so callers can request an authoritative snapshot instead of guessing.
 */
export class EventSequencer {
  private lastSeq = 0;
  private readonly eventIdCapacity: number;
  private readonly seenEventIds = new Set<string>();

  constructor(options: EventSequencerOptions = {}) {
    this.eventIdCapacity = options.eventIdCapacity ?? 512;
    if (this.eventIdCapacity <= 0) {
      throw new Error("eventIdCapacity must be positive.");
    }
  }

  accept(seq: number, eventId: string): SequenceAcceptResult {
    if (!Number.isSafeInteger(seq) || seq < 0) {
      return "stale";
    }
    if (eventId.length === 0) {
      return "stale";
    }
    if (this.seenEventIds.has(eventId)) {
      return "duplicate";
    }
    if (seq <= this.lastSeq) {
      return "stale";
    }
    if (seq > this.lastSeq + 1) {
      return "gap";
    }

    this.lastSeq = seq;
    this.seenEventIds.add(eventId);
    while (this.seenEventIds.size > this.eventIdCapacity) {
      const oldest = this.seenEventIds.values().next();
      if (oldest.done) {
        break;
      }
      this.seenEventIds.delete(oldest.value);
    }
    return "accepted";
  }

  reset(seq = 0): void {
    if (!Number.isSafeInteger(seq) || seq < 0) {
      throw new Error("seq must be a non-negative safe integer.");
    }
    this.lastSeq = seq;
    this.seenEventIds.clear();
  }

  get seq(): number {
    return this.lastSeq;
  }
}
