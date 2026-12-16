import { useState } from "react";
import type { FormEvent } from "react";
import { api, message, usePolled } from "./api";
import { InvitePhones } from "./InvitePhones";
import type { Conference, Sound } from "./types";

/** Create and end conferences, and play sounds to the people in them. */
export function Conferences() {
  const { data, error, reload } = usePolled<{ conferences: Conference[] }>("/conferences", 2000);
  const sounds = usePolled<{ sounds: Sound[] }>("/sounds", 60000);
  const [name, setName] = useState("");
  const [failed, setFailed] = useState("");

  /** Runs an action, shows why it failed if it did, and refreshes. */
  const run = async (action: () => Promise<unknown>) => {
    setFailed("");
    try {
      await action();
      return true;
    } catch (err) {
      setFailed(message(err));
      return false;
    } finally {
      await reload();
    }
  };

  const create = async (e: FormEvent) => {
    e.preventDefault();
    if (await run(() => api("/conferences", "POST", { name }))) setName("");
  };

  return (
    <section>
      <h2>Conferences</h2>
      <form className="toolbar" onSubmit={(e) => void create(e)}>
        <input
          aria-label="Conference name"
          placeholder="Name, such as sales"
          required
          maxLength={32}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <button type="submit">Create conference</button>
      </form>
      {failed && (
        <p className="notice" role="alert">
          {failed}
        </p>
      )}
      {error && error !== failed && <p className="notice">{error}</p>}
      <datalist id="sounds">
        {sounds.data?.sounds.map((s) => (
          <option key={s.id} value={s.id}>
            {s.text}
          </option>
        ))}
      </datalist>
      {data?.conferences.length === 0 && <p className="muted">No conferences are running.</p>}
      {data?.conferences.map((c) => (
        <ConferenceCard key={c.name} conf={c} run={run} />
      ))}
    </section>
  );
}

function ConferenceCard({ conf, run }: { conf: Conference; run: (action: () => Promise<unknown>) => Promise<boolean> }) {
  const [sound, setSound] = useState("");
  const [inviting, setInviting] = useState(false);
  const path = `/conferences/${encodeURIComponent(conf.name)}`;
  const callers = conf.participants.length;

  const end = () => {
    const people = callers === 1 ? "1 caller" : `${callers} callers`;
    if (callers > 0 && !window.confirm(`End "${conf.name}" and hang up ${people}?`)) return;
    void run(() => api(path, "DELETE"));
  };
  const play = (e: FormEvent) => {
    e.preventDefault();
    void run(() => api(`${path}/playback`, "POST", { sound: sound.trim() }));
  };

  return (
    <article className="card">
      <div className="toolbar">
        <h3>{conf.name}</h3>
        <button aria-expanded={inviting} onClick={() => setInviting((v) => !v)}>
          Invite phones
        </button>
        <button onClick={end}>End conference</button>
      </div>
      {callers === 0 ? (
        <p className="muted">No one has joined yet.</p>
      ) : (
        <ul>
          {conf.participants.map((p) => (
            <li key={p.id}>{[p.number || p.channel, p.name].filter(Boolean).join(", ")}</li>
          ))}
        </ul>
      )}
      {conf.ringing.length > 0 && <p role="status">Ringing {conf.ringing.join(", ")}…</p>}
      {inviting && <InvitePhones conf={conf} run={run} onDone={() => setInviting(false)} />}
      {conf.playing ? (
        <div className="toolbar">
          <span>Playing {conf.playing}</span>
          <button onClick={() => void run(() => api(`${path}/playback`, "DELETE"))}>Stop</button>
        </div>
      ) : (
        <form className="toolbar" onSubmit={play}>
          <input
            aria-label={`Sound to play in ${conf.name}`}
            placeholder="Choose a sound"
            list="sounds"
            required
            value={sound}
            onChange={(e) => setSound(e.target.value)}
          />
          <button type="submit">Play</button>
        </form>
      )}
    </article>
  );
}
