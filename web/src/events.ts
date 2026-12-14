import type { Envelope } from "./types";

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
