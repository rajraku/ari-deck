import { useCallback, useEffect, useMemo, useState } from "react";
import { Conferences } from "./Conferences";
import { Phones } from "./Phones";
import { Settings } from "./Settings";
import { Sounds } from "./Sounds";
import type { Capabilities } from "./types";
import { useEventStream } from "./useEventStream";

type Screen = "conferences" | "phones" | "sounds" | "settings";

export function App() {
  const [screen, setScreen] = useState<Screen>("conferences");
  const [caps, setCaps] = useState<Capabilities>();

  const load = useCallback(
    () =>
      fetch("/api/v1/system/capabilities")
        .then((r) => r.json() as Promise<Capabilities>)
        .then(setCaps)
        .catch(() => setCaps(undefined)),
    [],
  );
  // Check more often while a new server is connecting.
  const connecting = !!caps?.ari.configured && !caps.ari.connected;
  useEffect(() => {
    void load();
    const id = setInterval(() => void load(), connecting ? 1000 : 5000);
    return () => clearInterval(id);
  }, [load, connecting]);

  return (
    <div className="app">
      <header>
        <strong>AriDeck</strong>
        <nav>
          {(["conferences", "phones", "sounds", "settings"] as Screen[]).map((s) => (
            <button key={s} aria-current={screen === s} onClick={() => setScreen(s)}>
              {s[0].toUpperCase() + s.slice(1)}
            </button>
          ))}
        </nav>
        <AriBadge caps={caps} />
      </header>
      <main>
        {caps && !caps.ari.configured && screen !== "settings" && (
          <p className="notice">
            No Asterisk server is set yet. Set it on the{" "}
            <button className="link" onClick={() => setScreen("settings")}>
              Settings
            </button>{" "}
            screen.
          </p>
        )}
        {screen === "settings" ? (
          <Settings status={caps?.ari} onSaved={() => void load()} />
        ) : screen === "phones" ? (
          <Phones />
        ) : screen === "sounds" ? (
          <Sounds />
        ) : (
          <Conferences />
        )}
      </main>
      <EventConsole />
    </div>
  );
}

function AriBadge({ caps }: { caps?: Capabilities }) {
  if (!caps) return <span className="badge bad">Service unreachable</span>;
  const { ari } = caps;
  if (!ari.configured) return <span className="badge bad">No Asterisk server set</span>;
  return ari.connected ? (
    <span className="badge ok">Asterisk {ari.asterisk_version}</span>
  ) : (
    <span className="badge bad" title={ari.last_error}>
      ARI disconnected
    </span>
  );
}

/** The live event feed, on screen whichever page is open. */
function EventConsole() {
  const [paused, setPaused] = useState(false);
  const [filter, setFilter] = useState("");
  const { events, connected, clear } = useEventStream(paused);
  const shown = useMemo(
    () => events.filter((e) => !filter || e.type.toLowerCase().includes(filter.toLowerCase())),
    [events, filter],
  );

  return (
    <aside className="events" aria-label="Events">
      <div className="toolbar">
        <h2>Events</h2>
        <span className={connected ? "dot ok" : "dot bad"} aria-label={connected ? "live" : "offline"} />
        <input aria-label="Filter events by type" placeholder="Filter by type" value={filter} onChange={(e) => setFilter(e.target.value)} />
        <button onClick={() => setPaused((p) => !p)}>{paused ? "Resume" : "Pause"}</button>
        <button onClick={clear}>Clear</button>
      </div>
      <div className="feed">
        <table>
          <thead>
            <tr>
              <th>#</th>
              <th>Time</th>
              <th>Type</th>
              <th>Data</th>
            </tr>
          </thead>
          <tbody>
            {shown
              .slice()
              .reverse()
              .map((e) => (
                <tr key={`${e.seq}-${e.type}`}>
                  <td>{e.seq}</td>
                  <td>{new Date(e.time).toLocaleTimeString()}</td>
                  <td>{e.type}</td>
                  <td>
                    <details>
                      <summary>JSON</summary>
                      <pre>{JSON.stringify(e.data, null, 2)}</pre>
                    </details>
                  </td>
                </tr>
              ))}
          </tbody>
        </table>
        {shown.length === 0 && <p className="muted">Waiting for events…</p>}
      </div>
    </aside>
  );
}
