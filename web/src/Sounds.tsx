import { useState } from "react";
import { usePolled } from "./api";
import type { Sound } from "./types";

const MAX_SHOWN = 200;

/** Browse the sounds installed on Asterisk. */
export function Sounds() {
  const { data, error } = usePolled<{ sounds: Sound[] }>("/sounds", 60000);
  const [filter, setFilter] = useState("");
  const want = filter.trim().toLowerCase();
  const found = (data?.sounds ?? []).filter(
    (s) => s.id.toLowerCase().includes(want) || s.text?.toLowerCase().includes(want),
  );

  return (
    <section>
      <h2>Sounds</h2>
      <p className="muted">To play one, open Conferences and choose it there.</p>
      {error && <p className="notice">{error}</p>}
      {data && (
        <>
          <div className="toolbar">
            <input
              aria-label="Find a sound"
              placeholder="Find by name or words"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <span>
              {found.length} sounds{found.length > MAX_SHOWN && `, showing the first ${MAX_SHOWN}`}
            </span>
          </div>
          <table>
            <thead>
              <tr>
                <th>Name</th>
                <th>What it says</th>
              </tr>
            </thead>
            <tbody>
              {found.slice(0, MAX_SHOWN).map((s) => (
                <tr key={s.id}>
                  <td>{s.id}</td>
                  <td>{s.text}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </section>
  );
}
