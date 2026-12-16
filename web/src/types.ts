// Shapes shared with the Go service. Later these come from the generated
// OpenAPI client.

export interface Envelope {
  seq: number;
  type: string;
  time: string;
  refs?: { kind: string; id: string }[];
  data?: unknown;
}

export interface AriStatus {
  configured: boolean;
  connected: boolean;
  app: string;
  asterisk_version?: string;
  since?: string;
  last_error?: string;
}

export interface Capabilities {
  version: string;
  ari: AriStatus;
}

/** The Asterisk server as the service shows it: never the password itself. */
export interface AriServer {
  url: string;
  user: string;
  password_set: boolean;
  from_config: boolean;
}

export interface Phone {
  number: string;
  technology: string;
  state: string;
  calls: number;
}

export interface Sound {
  id: string;
  text?: string;
}

export interface Conference {
  name: string;
  participants: { id: string; number?: string; name?: string; channel: string }[];
  /** Numbers of invited phones that haven't answered yet. */
  ringing: string[];
  /** The sound being played, if any. */
  playing?: string;
}

export interface Invited {
  ringing: string[];
  failed: { phone: string; reason: string }[];
}
