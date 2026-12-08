import { describe, expect, it } from "vitest";
import { formatAgo, formatContext, usageTone } from "./modelUsage";

describe("usageTone", () => {
  it.each([
    [100, 0, "green"],
    [99, 1, "yellow"],
    [50, 50, "yellow"],
    [49, 51, "red"],
    [0, 100, "red"],
    [78, 22, "yellow"],
  ])("gpu %i / cpu %i is %s", (gpu, cpu, tone) => {
    expect(usageTone(gpu, cpu)).toBe(tone);
  });
});

describe("formatting", () => {
  it("formats context length", () => {
    expect(formatContext(16384)).toBe("16k context");
    expect(formatContext(2048)).toBe("2k context");
    expect(formatContext(1536)).toBe("1.5k context");
    expect(formatContext(512)).toBe("512 context");
  });
  it("formats elapsed time", () => {
    const now = Date.parse("2026-01-01T12:00:00Z");
    expect(formatAgo("2026-01-01T11:59:50Z", now)).toBe("just now");
    expect(formatAgo("2026-01-01T11:56:00Z", now)).toBe("4 min ago");
    expect(formatAgo("2026-01-01T09:00:00Z", now)).toBe("3 h ago");
  });
});
