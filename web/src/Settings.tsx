import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { api, message } from "./api";
import type { AriServer, AriStatus } from "./types";

const PATH = "/settings/ari";

/** Sets the Asterisk server. The saved password never comes back here. */
export function Settings({ status, onSaved }: { status?: AriStatus; onSaved: () => void }) {
  const [server, setServer] = useState<AriServer>();
  const [url, setURL] = useState("");
  const [user, setUser] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const show = (s: AriServer) => {
    setServer(s);
    setURL(s.url);
    setUser(s.user);
    setPassword("");
  };

  useEffect(() => {
    api<AriServer>(PATH)
      .then(show)
      .catch((err: unknown) => setError(message(err)));
  }, []);

  const save = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      show(await api<AriServer>(PATH, "PUT", { url, user, password }));
      onSaved();
    } catch (err) {
      setError(message(err));
    } finally {
      setBusy(false);
    }
  };

  const locked = !server || server.from_config;
  const keepsPassword = !!server?.password_set && url === server.url && user === server.user;

  return (
    <section className="settings">
      <h2>Asterisk server</h2>
      <LinkStatus status={status} />
      {server?.from_config && (
        <p className="muted">
          This server is set in AriDeck's config file or environment. Change it there, then restart AriDeck.
        </p>
      )}
      <form onSubmit={(e) => void save(e)}>
        <fieldset disabled={locked || busy}>
          <label>
            ARI URL
            <input
              type="url"
              required
              placeholder="http://127.0.0.1:8088/ari"
              value={url}
              onChange={(e) => setURL(e.target.value)}
            />
          </label>
          <small className="muted">If AriDeck runs in a container, localhost means that container.</small>
          <label>
            User name
            <input required autoComplete="off" value={user} onChange={(e) => setUser(e.target.value)} />
          </label>
          <label>
            Password
            <input
              type="password"
              autoComplete="new-password"
              required={!keepsPassword}
              placeholder={keepsPassword ? "Saved. Leave blank to keep it." : ""}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>
          <button type="submit">{busy ? "Connecting…" : "Save and connect"}</button>
        </fieldset>
      </form>
      {error && (
        <p className="notice" role="alert">
          {error}
        </p>
      )}
      <p className="muted">AriDeck has no sign-in yet: anyone who can open this page can change the server.</p>
    </section>
  );
}

function LinkStatus({ status }: { status?: AriStatus }) {
  let text = "No server is set.";
  if (!status) text = "AriDeck can't be reached.";
  else if (status.connected) text = `Connected to Asterisk ${status.asterisk_version ?? ""}.`;
  else if (status.configured) text = status.last_error ? `Not connected: ${status.last_error}` : "Connecting…";
  return <p role="status">{text}</p>;
}
