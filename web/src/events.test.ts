import { describe, expect, it } from "vitest";
import { feedRows, appendCapped, streamURL } from "./events";

const ev = (seq: number) => ({ seq, type: "T", time: "" });

describe("appendCapped", () => {
  it("drops the oldest once full", () => {
    let list = [ev(1), ev(2), ev(3)];
    list = appendCapped(list, ev(4), 3);
    expect(list.map((e) => e.seq)).toEqual([2, 3, 4]);
  });
});

describe("streamURL", () => {
  it("uses wss on https and resumes from a sequence", () => {
    expect(streamURL({ protocol: "https:", host: "pbx.example" }, 42)).toBe(
      "wss://pbx.example/api/v1/stream?since=42",
    );
  });
});

it("puts calls before what they caused, and filters by kind or text", () => {
  const call = (seq: number, type: string, call: string, start: string, status?: number) => ({
    seq, type, time: "2026-01-01T00:00:01Z", data: { trace_id: "t", call, start, status, duration_ms: 2 },
  });
  const events = [
    { seq: 1, type: "BridgeCreated", time: "2026-01-01T00:00:00.0012Z" },
    call(2, "arideck.http", "POST /ari/bridges/x", "2026-01-01T00:00:00.00105Z", 200),
    call(3, "arideck.ari-go", "Bridge().Create(x)", "2026-01-01T00:00:00.001Z"),
    call(4, "arideck.action", "POST /api/v1/conferences", "2026-01-01T00:00:00Z", 409),
  ];
  const rows = feedRows(events, "");
  expect(rows.map((r) => r.kind)).toEqual(["event", "http", "ari-go", "action"]);
  expect(rows[1].result).toBe("200, 2.0 ms");
  expect(rows.map((r) => r.failed)).toEqual([false, false, false, true]);
  expect(feedRows(events, "ari-go")).toHaveLength(1);
  expect(feedRows(events, "bridgecreated")).toHaveLength(1);
});
