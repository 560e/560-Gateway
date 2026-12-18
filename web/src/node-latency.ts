import { useCallback, useEffect, useRef, useState } from "react";

type Sample = {
  Name: string;
  Delay: number;
  QUIC?: "ok" | "failed" | "unsupported";
  GoogleTLS?: { Verified: boolean; SHA256: string; EmbeddedSCTs: number; Expires: string };
  FirstMS?: number;
  SecondMS?: number;
  error?: string;
  history?: number[];
  mean?: number;
  median?: number;
  peak?: number;
  failure?: number;
};
type Probe = (
  path: string,
  payload: { Settings: { Devices: string[]; ProbeQUIC: boolean } },
) => Promise<Sample[]>;

export function useNodeLatency(
  names: string[],
  request: Probe,
  enabled: boolean,
  light = false,
) {
  const [automatic, toggle] = useState(true);
  const [samples, setSamples] = useState(new Map<string, Sample>());
  const [order, setOrder] = useState(new Map<string, number>());
  const [testing, setTesting] = useState<string[]>([]);
  const inflight = useRef(false);
  const cursor = useRef(0);
  const measure = useCallback(
    async (devices: string[], sort = false, probeQUIC = false) => {
      if (!enabled || !devices.length || inflight.current) return;
      inflight.current = true;
      setTesting(devices);
      try {
        const rows = await request("proxy/batch", {
          Settings: { Devices: devices, ProbeQUIC: probeQUIC },
        });
        if (sort) setOrder(new Map(rows.map((r, i) => [r.Name, i])));
        setSamples((prev) => {
          const next = new Map(prev);
          for (const row of rows) {
            const history = [
              ...(prev.get(row.Name)?.history || []),
              row.Delay,
            ].slice(-20);
            const valid = history.filter((n) => n > 0).sort((a,b) => a-b);
            const mid = Math.floor(valid.length / 2);
            next.set(row.Name, {
              ...row,
              QUIC: row.QUIC ?? prev.get(row.Name)?.QUIC,
              history,
              median: valid.length ? Math.round((valid[mid]+valid[Math.floor((valid.length-1)/2)])/2) : undefined,
              peak: valid[valid.length-1],
              mean: valid.length
                ? Math.round(
                    valid.reduce((sum, n) => sum + n, 0) / valid.length,
                  )
                : undefined,
              failure: Math.round(
                (100 * (history.length - valid.length)) / history.length,
              ),
            });
          }
          return next;
        });
      } catch (e) {
        const error = e instanceof Error ? e.message : "测速失败";
        setSamples((prev) => {
          const next = new Map(prev);
          for (const Name of devices)
            next.set(Name, { ...prev.get(Name), Name, Delay: 0, error });
          return next;
        });
      } finally {
        inflight.current = false;
        setTesting([]);
      }
    },
    [request, enabled],
  );

  // Background status refreshes replace the items array even when names haven't changed.
  const key = JSON.stringify(names);
  useEffect(() => {
    if (!automatic || !enabled) return;
    const list: string[] = JSON.parse(key);
    if (!list.length) return;
    function tick() {
      if (
        inflight.current ||
        document.hidden ||
        document.querySelector("dialog[open]")
      )
        return;
      if (cursor.current >= list.length) cursor.current = 0;
      const batch = list.slice(cursor.current, cursor.current + (light ? 4 : 20));
      cursor.current += batch.length;
      void measure(batch);
    }
    let timer: number;
    function resume() {
      window.clearInterval(timer);
      if (!document.hidden) {
        tick();
        timer = window.setInterval(tick, light ? 10000 : 2000);
      }
    }
    resume();
    document.addEventListener("visibilitychange", resume);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", resume);
    };
  }, [automatic, enabled, key, measure, light]);

  return { automatic, toggle, samples, testing, measure, order };
}
