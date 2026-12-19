import { useState } from "react";
import type { FormEvent } from "react";
import { api, usePolled } from "./api";
import type { Conference, Invited, Phone } from "./types";

const idOf = (p: Phone) => `${p.technology}/${p.number}`;

interface Props {
  conf: Conference;
  run: (action: () => Promise<unknown>) => Promise<boolean>;
  onDone: () => void;
}

/** Pick online phones for AriDeck to call into a conference. */
export function InvitePhones({ conf, run, onDone }: Props) {
  const { data, error } = usePolled<{ phones: Phone[] }>("/phones", 3000);
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const [filter, setFilter] = useState("");

  const here = new Set([...conf.ringing, ...conf.participants.map((p) => p.number)]);
  const free = (data?.phones ?? []).filter((p) => p.state === "online" && !here.has(p.number));
  const shown = free.filter((p) => p.number.includes(filter.trim()));
  // A picked phone may have gone offline since.
  const chosen = free.map(idOf).filter((id) => picked.has(id));

  const pick = (ids: string[], on: boolean) =>
    setPicked((old) => {
      const next = new Set(old);
      for (const id of ids) {
        if (on) next.add(id);
        else next.delete(id);
      }
      return next;
    });

  const invite = async (e: FormEvent) => {
    e.preventDefault();
    const ok = await run(async () => {
      const path = `/conferences/${encodeURIComponent(conf.name)}/invitations`;
      const { failed } = await api<Invited>(path, "POST", { phones: chosen });
      if (failed.length > 0) {
        throw new Error(`Could not call ${failed.map((f) => `${f.phone} (${f.reason})`).join(", ")}.`);
      }
    });
    if (ok) onDone();
  };

  return (
    <form className="invite" onSubmit={(e) => void invite(e)}>
      {error && <p className="notice">{error}</p>}
      {data && free.length === 0 && <p className="muted">No other phones are online. A phone must be signed in to Asterisk before you can invite it.</p>}
      {free.length > 0 && (
        <>
          <div className="toolbar">
            <input
              aria-label="Find a phone to invite"
              placeholder="Find a number"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <button type="button" onClick={() => pick(shown.map(idOf), true)}>
              Select all
            </button>
            <button type="button" onClick={() => setPicked(new Set())}>
              Clear
            </button>
          </div>
          <ul>
            {shown.map((p) => (
              <li key={idOf(p)}>
                <label>
                  <input
                    type="checkbox"
                    checked={picked.has(idOf(p))}
                    onChange={(e) => pick([idOf(p)], e.target.checked)}
                  />{" "}
                  {p.number}
                  {p.calls > 0 && <span className="muted"> (in a call)</span>}
                </label>
              </li>
            ))}
          </ul>
          <button type="submit" disabled={chosen.length === 0}>
            {chosen.length === 1 ? "Call 1 phone" : `Call ${chosen.length} phones`}
          </button>
        </>
      )}
    </form>
  );
}
