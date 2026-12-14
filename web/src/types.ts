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
