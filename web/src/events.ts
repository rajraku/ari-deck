import type { CallData, Envelope } from "./types";

/** Keep at most `max` events, newest last. */
export function appendCapped(list: Envelope[], e: Envelope, max: number): Envelope[] {
  const next = list.length >= max ? list.slice(list.length - max + 1) : list.slice();
  next.push(e);
  return next;
}

/** Build the event stream URL on the same origin as the page. */
export function streamURL(loc: { protocol: string; host: string }, since?: number): string {
  const proto = loc.protocol === "https:" ? "wss:" : "ws:";
  const q = since ? `?since=${since}` : "";
  return `${proto}//${loc.host}/api/v1/stream${q}`;
}

export interface FeedRow {
  kind: "action" | "ari-go" | "http" | "event";
  /** Microseconds since 1970: calls are often less than a millisecond apart. */
  at: number;
  /** The event's type, or the call. */
  text: string;
  /** How a call went, such as "201, 4 ms". */
  result?: string;
  failed: boolean;
  event: Envelope;
}

const LABELS: Record<string, FeedRow["kind"]> = {
  "arideck.action": "action",
  "arideck.ari-go": "ari-go",
  "arideck.http": "http",
};

function micros(time: string): number {
  const [, seconds, fraction = ""] = /^([^.Z]+)(?:\.(\d+))?Z$/.exec(time) ?? [];
  return Date.parse(`${seconds}Z`) * 1000 + Number(fraction.slice(0, 6).padEnd(6, "0"));
}

/** One line of the feed for an ARI event or one of AriDeck's own calls. */
export function feedRow(event: Envelope): FeedRow {
  const kind = LABELS[event.type];
  if (!kind) return { kind: "event", at: micros(event.time), text: event.type, failed: false, event };
  const c = event.data as CallData;
  return {
    kind,
    at: micros(c.start),
    text: c.call,
    result: [c.status, `${c.duration_ms < 10 ? c.duration_ms.toFixed(1) : Math.round(c.duration_ms)} ms`, c.error]
      .filter(Boolean)
      .join(", "),
    failed: !!c.error || (c.status ?? 0) >= 400,
    event,
  };
}

const ORDER = ["action", "ari-go", "http", "event"];

/**
 * The feed, newest first. Calls arrive once finished, so they are put back
 * at the time they started: before the requests and events they caused.
 */
export function feedRows(events: Envelope[], filter: string): FeedRow[] {
  const want = filter.trim().toLowerCase();
  return events
    .map(feedRow)
    .filter((r) => !want || `${r.kind} ${r.text}`.toLowerCase().includes(want))
    .sort((a, b) => b.at - a.at || ORDER.indexOf(b.kind) - ORDER.indexOf(a.kind) || b.event.seq - a.event.seq);
}
