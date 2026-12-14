import { useEffect, useRef, useState } from "react";
import { appendCapped, streamURL } from "./events";
import type { Envelope } from "./types";

const MAX_EVENTS = 1000;

/**
 * Connects to the service's event WebSocket and keeps the latest events.
 * On "arideck.lagged" or a dropped connection it reconnects and resumes
 * from the last sequence number it saw.
 */
export function useEventStream(paused: boolean) {
  const [events, setEvents] = useState<Envelope[]>([]);
  const [connected, setConnected] = useState(false);
  const lastSeq = useRef(0);
  const pausedRef = useRef(paused);
  pausedRef.current = paused;

  useEffect(() => {
    let ws: WebSocket | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;

    const open = () => {
      ws = new WebSocket(streamURL(window.location, lastSeq.current));
      ws.onopen = () => setConnected(true);
      ws.onmessage = (msg) => {
        const e = JSON.parse(msg.data as string) as Envelope;
        if (e.seq) lastSeq.current = Math.max(lastSeq.current, e.seq);
        if (!pausedRef.current) setEvents((list) => appendCapped(list, e, MAX_EVENTS));
      };
      ws.onclose = () => {
        setConnected(false);
        if (!stopped) retry = setTimeout(open, 2000);
      };
    };
    open();

    return () => {
      stopped = true;
      clearTimeout(retry);
      ws?.close();
    };
  }, []);

  return { events, connected, clear: () => setEvents([]) };
}
