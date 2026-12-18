import { useState } from "react";
import { usePolled } from "./api";
import type { Phone } from "./types";

/** Every endpoint Asterisk knows, with whether it is signed in. */
export function Phones() {
  const { data, error } = usePolled<{ phones: Phone[] }>("/phones", 3000);
  const [filter, setFilter] = useState("");
  const [onlineOnly, setOnlineOnly] = useState(false);

  const phones = data?.phones ?? [];
  const online = phones.filter((p) => p.state === "online").length;
  const shown = phones.filter((p) => p.number.includes(filter.trim()) && (!onlineOnly || p.state === "online"));

  return (
    <section className="grid-screen">
      <h2>Phones</h2>
      {error && <p className="notice">{error}</p>}
      {data && (
        <>
          <div className="toolbar">
            <span>
              {phones.length} phones, {online} online
            </span>
            <input
              aria-label="Find a number"
              placeholder="Find a number"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <label>
              <input type="checkbox" checked={onlineOnly} onChange={(e) => setOnlineOnly(e.target.checked)} /> Online
              only
            </label>
          </div>
          <div className="grid-scroll">
            <table>
              <thead>
                <tr>
                  <th>Number</th>
                  <th>Status</th>
                  <th>Calls</th>
                  <th>Type</th>
                </tr>
              </thead>
              <tbody>
                {shown.map((p) => (
                  <tr key={`${p.technology}/${p.number}`}>
                    <td>{p.number}</td>
                    <td>
                      <span className={p.state === "online" ? "dot ok" : "dot off"} />{" "}
                      {p.state[0].toUpperCase() + p.state.slice(1)}
                    </td>
                    <td>{p.calls || ""}</td>
                    <td>{p.technology}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {shown.length === 0 && <p className="muted">No phones match.</p>}
        </>
      )}
    </section>
  );
}
