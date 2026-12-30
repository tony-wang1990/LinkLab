import { describe, expect, it } from "vitest";
import { formatBps, formatBytes, formatUptime } from "./format";
import { createT } from "./i18n";

describe("format helpers", () => {
  it("never turns null/undefined into zero", () => {
    expect(formatBps(null)).toBe("—");
    expect(formatBps(undefined)).toBe("—");
    expect(formatBytes(null)).toBe("—");
    expect(formatUptime(undefined)).toBe("—");
  });

  it("formats network rates and byte totals cleanly", () => {
    expect(formatBps(125_000_000)).toBe("125.0 Mbps");
    expect(formatBps(2_500_000_000)).toBe("2.50 Gbps");
    expect(formatBytes(1024 * 1024 * 512)).toBe("512 MB");
    expect(formatUptime(90061)).toBe("1d 1h");
  });
});

describe("i18n dictionary", () => {
  it("returns localized EN and ZH labels", () => {
    const en = createT("en");
    const zh = createT("zh");
    expect(en("demo.badge")).toContain("Demo");
    expect(zh("demo.badge")).toContain("演示");
    expect(zh("upd.fleetRollout")).toContain("备用优先");
  });
});
