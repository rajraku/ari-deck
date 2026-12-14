import { useEffect, useMemo, useState } from "react";
import type { Capabilities } from "./types";
import { useEventStream } from "./useEventStream";

type Screen = "events" | "conferences" | "phones" | "sounds" | "settings";

export function App() {
  const [screen, setScreen] = useState<Screen>("events");
  const [caps, setCaps] = useState<Capabilities>();

  useEffect(() => {
    const load = () =>
      fetch("/api/v1/system/capabilities")
        .then((r) => r.json() as Promise<Capabilities>)
        .then(setCaps)
        .catch(() => setCaps(undefined));
    load();
    const id = setInterval(load, 5000);
    return () => clearInterval(id);
  }, []);

  return (
    <div className="app">
      <header>
        <strong>AriDeck</strong>
        <nav>
          {(["conferences", "phones", "sounds", "events", "settings"] as Screen[]).map((s) => (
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
            No Asterisk server is set yet. An admin sets it on the{" "}
            <button className="link" onClick={() => setScreen("settings")}>
              Settings
            </button>{" "}
            screen.
          </p>
        )}
        {screen === "events" ? (
          <EventConsole />
        ) : screen === "settings" ? (
          <SettingsPlaceholder caps={caps} />
        ) : (
          <ComingSoon screen={screen} />
        )}
      </main>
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

function ComingSoon({ screen }: { screen: Screen }) {
  return <p className="muted">The {screen} screen arrives in v0.1.</p>;
}

// The real Settings screen (admin only, server saved in the database,
// password write-only and encrypted with the secret key) arrives in v0.1.
function SettingsPlaceholder({ caps }: { caps?: Capabilities }) {
  return (
    <section>
      <h2>Asterisk server</h2>
      <p className="muted">
        {caps?.ari.configured
          ? "AriDeck is using the server from its config file."
          : "No server is set."}{" "}
        Editing the server here arrives in v0.1. Until then, set ari.url and the ARI password in the config file or
        environment, then restart AriDeck.
      </p>
    </section>
  );
}

function EventConsole() {
  const [paused, setPaused] = useState(false);
  const [filter, setFilter] = useState("");
  const { events, connected, clear } = useEventStream(paused);
  const shown = useMemo(
    () => events.filter((e) => !filter || e.type.toLowerCase().includes(filter.toLowerCase())),
    [events, filter],
  );

  return (
    <section>
      <div className="toolbar">
        <span className={connected ? "dot ok" : "dot bad"} aria-label={connected ? "live" : "offline"} />
        <input placeholder="Filter by type" value={filter} onChange={(e) => setFilter(e.target.value)} />
        <button onClick={() => setPaused((p) => !p)}>{paused ? "Resume" : "Pause"}</button>
        <button onClick={clear}>Clear</button>
      </div>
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
    </section>
  );
}
