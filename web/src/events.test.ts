import { describe, expect, it } from "vitest";
import { appendCapped, streamURL } from "./events";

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
