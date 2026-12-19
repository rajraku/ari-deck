import { useState } from "react";
import { usePolled } from "./api";
import type { Sound } from "./types";

const MAX_SHOWN = 200;
const KINDS = ["Built-in", "Custom"];

/**
 * Whether a sound was added to Asterisk rather than shipped with it. Asterisk
 * doesn't say, but its own sounds all have a description and added ones don't.
 */
export function isCustom(s: Sound): boolean {
  return s.id.startsWith("custom/") || !s.text;
}

/** Browse the sounds installed on Asterisk. */
export function Sounds() {
  const { data, error } = usePolled<{ sounds: Sound[] }>("/sounds", 60000);
  const [filter, setFilter] = useState("");
  // The kinds switched on. None means no filter, so it shows every sound.
  const [kinds, setKinds] = useState<string[]>([]);
  const toggle = (k: string) =>
    setKinds((on) => (on.includes(k) ? on.filter((x) => x !== k) : [...on, k]));
  const want = filter.trim().toLowerCase();
  const found = (data?.sounds ?? []).filter(
    (s) =>
      (kinds.length === 0 || kinds.includes(isCustom(s) ? "Custom" : "Built-in")) &&
      (s.id.toLowerCase().includes(want) || s.text?.toLowerCase().includes(want)),
  );

  return (
    <section className="grid-screen">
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
            <div className="choices" role="group" aria-label="Kind of sound">
              {KINDS.map((k) => (
                <button key={k} aria-pressed={kinds.includes(k)} onClick={() => toggle(k)}>
                  {k}
                </button>
              ))}
            </div>
            <span>
              {found.length} sounds{found.length > MAX_SHOWN && `, showing the first ${MAX_SHOWN}`}
            </span>
            <span className="key" aria-hidden="true">
              <span className="swatch" /> Custom
            </span>
          </div>
          <div className="grid-scroll">
            <table>
              <thead>
                <tr>
                  <th>Name</th>
                  <th>What it says</th>
                </tr>
              </thead>
              <tbody>
                {found.slice(0, MAX_SHOWN).map((s) => (
                  <tr key={s.id} className={isCustom(s) ? "custom" : undefined}>
                    <td>
                      {s.id}
                      {isCustom(s) && <span className="sr-only"> (custom)</span>}
                    </td>
                    <td>{s.text}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </section>
  );
}
