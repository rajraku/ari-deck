import { useCallback, useEffect, useState } from "react";

/** Calls the service under /api/v1. Throws an Error with its explanation. */
export async function api<T>(path: string, method = "GET", body?: unknown): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      method,
      headers: body === undefined ? undefined : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new Error("AriDeck can't be reached. Is it running?");
  }
  if (!res.ok) {
    const problem = (await res.json().catch(() => undefined)) as { detail?: string } | undefined;
    throw new Error(problem?.detail ?? `AriDeck answered ${res.status} ${res.statusText}`);
  }
  return (res.status === 204 ? undefined : await res.json()) as T;
}

export function message(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}

/** Loads path now and again every few seconds while the screen is open. */
export function usePolled<T>(path: string, everyMs: number) {
  const [data, setData] = useState<T>();
  const [error, setError] = useState("");

  const reload = useCallback(async () => {
    try {
      setData(await api<T>(path));
      setError("");
    } catch (err) {
      setError(message(err));
    }
  }, [path]);

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    const tick = async () => {
      await reload();
      if (!stopped) timer = setTimeout(() => void tick(), everyMs);
    };
    void tick();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [reload, everyMs]);

  return { data, error, reload };
}
