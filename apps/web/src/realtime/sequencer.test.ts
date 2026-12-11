import { describe, expect, it } from "vitest";

import { EventSequencer } from "./sequencer";

describe("EventSequencer", () => {
  it("accepts the next contiguous sequence once", () => {
    const sequencer = new EventSequencer();

    expect(sequencer.accept(1, "event-1")).toBe("accepted");
    expect(sequencer.accept(1, "event-1")).toBe("duplicate");
    expect(sequencer.accept(1, "event-1-different-id")).toBe("stale");
    expect(sequencer.accept(2, "event-2")).toBe("accepted");
    expect(sequencer.seq).toBe(2);
  });

  it("reports gaps without moving the cursor", () => {
    const sequencer = new EventSequencer();

    expect(sequencer.accept(1, "event-1")).toBe("accepted");
    expect(sequencer.accept(4, "event-4")).toBe("gap");
    expect(sequencer.seq).toBe(1);
    expect(sequencer.accept(2, "event-2")).toBe("accepted");
  });

  it("retains a bounded event-id window", () => {
    const sequencer = new EventSequencer({ eventIdCapacity: 2 });

    expect(sequencer.accept(1, "event-1")).toBe("accepted");
    expect(sequencer.accept(2, "event-2")).toBe("accepted");
    expect(sequencer.accept(3, "event-3")).toBe("accepted");
    expect(sequencer.accept(1, "event-1")).toBe("stale");
    expect(sequencer.accept(2, "event-2")).toBe("duplicate");
    expect(sequencer.seq).toBe(3);
  });
});
