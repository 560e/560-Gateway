import { DataTable } from "./data-table";
import { pages, sections, currentPage } from "./navigation";
import { SiteList, type SiteDrafts } from "./site-list";
import { PageHelp, EditToggle } from "./page-tools";
import { OperationDialog } from "./operation-result";
import { Summary } from "./summary";
import { Panel } from "./panel";
import { Routing, Meters } from "./routing";
import { ChangeReview } from "./change-review";
import { Badge, SwitchRow, meshState } from "./status";
import { MeshExit } from "./mesh-exit";
import { MeshImport, type Parsed as MeshCommand } from "./mesh-import";
import { Fact, InfoCard } from "./cards";
import type { MeshDraft } from "./enrollment";
import { SiteProvider, Copyright, useSite, type Site } from "./site";
import { Controls, Preflight } from "./controls";
import {
  Fragment,
  useLayoutEffect,
  useRef,
  useEffect,
  useState,
  type FormEvent,
  type ReactNode,
} from "react";
import { createRoot } from "react-dom/client";
import {
  PanelLeft,
  PlugZap,
  Route,
  Cpu,
  Sun,
  Moon,
  MemoryStick,
  HardDrive,
  Download,
  Clock3,
  Cable,
  Globe2,
  Network,
  Thermometer,
  Gauge,
  Waypoints,
  ChevronDown,
  ChevronRight,
  ArrowDownLeft,
  ArrowUpRight,
  LogOut,
  Menu,
  RefreshCw,
  Zap,
} from "lucide-react";
import { Button as B } from "./button";
import "./style.css";
import "./system.css";
import { Entrance } from "./entrance";
import "./coastal.css";
import "./tide.css";

type Data = Record<string, any>;
let csrf = "";
async function api(
  path: string,
  body?: Data,
  method = body ? "POST" : "GET",
  retry = 0,
): Promise<any> {
  const r = await fetch("/api/v1/" + path, {
    method,
    headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf },
    body: body && JSON.stringify(body),
  });
  const j = await r.json();
  if (!j.ok) {
    if (r.status === 428 && path.endsWith("/confirm") && retry < 6) {
      await new Promise((r) => setTimeout(r, 150));
      return api(path, body, method, retry + 1);
    }
    if (r.status === 401 && csrf) {
      csrf = "";
      location.reload();
    }
    throw Error(j.error.message);
  }
  return j.data;
}
function Brand({ compact = false }: { compact?: boolean }) {
  const { site, defaults } = useSite();
  return (
    <div className="brand">
      <img src="/gateway.svg" width="46" height="40" alt="" />
      <span title={site.name}>
        {compact && site.name === defaults.name ? "五六零网关" : site.name}
      </span>
    </div>
  );
}
function Field({ label, icon, ...rest }: any) {
  return (
    <label>
      {label}
      <div className="field">
        {icon}
        <input required {...rest} />
      </div>
    </label>
  );
}
function Line({ title, value }: { title: ReactNode; value: ReactNode }) {
  return (
    <div className="line">
      <span>{title}</span>
      <strong>{value || "—"}</strong>
    </div>
  );
}
const fmt = (n: number) =>
  n >= 1073741824
    ? (n / 1073741824).toFixed(2) + " GB"
    : n >= 1048576
      ? (n / 1048576).toFixed(1) + " MB"
      : n >= 1024
        ? (n / 1024).toFixed(1) + " KB"
        : Math.round(n) + " B";
const split = (v: string) => v.split(/[,，\s]+/).filter(Boolean);
function save(d: Data, name: string) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob([JSON.stringify(d, null, 2)], { type: "application/json" }),
  );
  a.download = name + ".json";
  a.click();
  URL.revokeObjectURL(a.href);
}
function Overview({
  seconds,
  samples,
  mesh,
  proxy,
}: {
  seconds: number;
  samples: Data[];
  mesh: Data;
  proxy: Data;
}) {
  const s = samples.at(-1)!;
  const [hover, setHover] = useState<number | null>(null);
  const windowSamples = samples.filter(
    (v) => v.time >= s.time - seconds * 1000,
  );
  const seq = windowSamples.slice(1).map((v, i) => {
    const p = windowSamples[i],
      dt = Math.max(0.01, (v.time - p.time) / 1000);
    return {
      memory: v.total ? 100 * (1 - v.avail / v.total) : 0,
      disk: v.disk ? 100 * (1 - v.free / v.disk) : 0,
      uptime: v.uptime,
      cpu: 100 * (1 - (v.idle - p.idle) / Math.max(1, v.ticks - p.ticks)),
      rx: Math.max(0, (v.rx - p.rx) / dt),
      tx: Math.max(0, (v.tx - p.tx) / dt),
    };
  });
  // Plot the observed interval, including irregular gaps after a reconnect.
  function x(index: number, width: number) {
    if (seq.length < 2) return width;
    const start = windowSamples[1].time;
    return (
      (width * (windowSamples[index + 1].time - start)) /
      Math.max(1, s.time - start)
    );
  }
  function curve(values: number[], width: number) {
    return values
      .map((y, i) => {
        const right = x(i, width);
        if (!i) return "M0 " + y;
        const mid = (right + x(i - 1, width)) / 2;
        return ["C", mid, values[i - 1], mid, y, right, y].join(" ");
      })
      .join(" ");
  }
  const last = seq.at(-1),
    max = Math.max(1024, ...seq.flatMap((x) => [x.rx, x.tx]));
  const hoveredIndex =
    hover === null || seq.length < 2
      ? null
      : seq.reduce(
          (best, _, j) =>
            Math.abs(x(j, 1) - hover) < Math.abs(x(best, 1) - hover) ? j : best,
          0,
        );
  const stamp = (time: number) =>
    new Date(time).toLocaleTimeString("zh-CN", { hour12: false });
  return (
    <>
      <ul className="metrics">
        {(
          [
            [
              "CPU 使用率",
              "cpu",
              Cpu,
              last?.cpu,
              s.cores
                ? s.cores + " 核 · " + s.arch
                : s.arch + " · v" + s.version,
            ],
            [
              "内存使用率",
              "memory",
              MemoryStick,
              s.total ? 100 * (1 - s.avail / s.total) : undefined,
              s.total
                ? fmt((s.total - s.avail) * 1024) + " / " + fmt(s.total * 1024)
                : "容量未知",
            ],
            [
              "磁盘使用率",
              "disk",
              HardDrive,
              s.disk ? 100 * (1 - s.free / s.disk) : undefined,
              s.blockSize
                ? fmt((s.disk - s.free) * s.blockSize) +
                  " / " +
                  fmt(s.disk * s.blockSize)
                : "根分区",
            ],
            [
              "运行时间",
              "uptime",
              Clock3,
              s.uptime,
              (Math.floor(s.uptime / 3600) % 24) +
                " 小时 " +
                (Math.floor(s.uptime / 60) % 60) +
                " 分",
            ],
          ] as const
        ).map(([name, key, Icon, value, detail]) => {
          const series = seq.map((v) => v[key]);
          const min = Math.min(...series);
          const span = Math.max(0.1, Math.max(...series) - min);
          const trend = curve(
            series.map((v) => 26 - (22 * (v - min)) / span),
            80,
          );
          return (
            <InfoCard key={key}>
              <i className="metric-art" aria-hidden="true" />
              <small>
                <Icon size={20} aria-hidden="true" />
                {name}
              </small>
              <div className="metric-value">
                <h2>
                  {value == null
                    ? key === "cpu"
                      ? "采样中"
                      : "—"
                    : key === "uptime"
                      ? Math.floor(value / 86400) + " 天"
                      : value.toFixed(1) + "%"}
                </h2>
                {seq.length > 1 && value != null && (
                  <svg
                    className="spark"
                    viewBox="0 0 80 30"
                    preserveAspectRatio="none"
                    role="img"
                    aria-label={name + "近期变化"}
                  >
                    <defs>
                      <linearGradient id={"spark-" + key} x2="0" y2="1">
                        <stop stopColor="currentColor" stopOpacity=".26" />
                        <stop
                          offset="1"
                          stopColor="currentColor"
                          stopOpacity="0"
                        />
                      </linearGradient>
                    </defs>
                    <path
                      fill={"url(#spark-" + key + ")"}
                      d={trend + " L80 30 H0 Z"}
                    />
                    <path
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="2.3"
                      strokeLinejoin="round"
                      d={trend}
                    />
                  </svg>
                )}
              </div>
              <span>{detail}</span>
            </InfoCard>
          );
        })}
      </ul>
      <div className="columns">
        <Panel
          title="接口流量"
          action={
            <div className="rates">
              <span>接收 <b>{last ? fmt(last.rx) + "/s" : "—"}</b></span>
              <span>发送 <b>{last ? fmt(last.tx) + "/s" : "—"}</b></span>
            </div>
          }
        >
          <div className="plot" onPointerLeave={() => setHover(null)}>
            <div className="scale" aria-hidden="true">
              {[1, 0.75, 0.5, 0.25, 0].map((n) => (
                <span key={n}>{fmt(max * n)}</span>
              ))}
            </div>
            <svg
              className="chart"
              role="img"
              aria-label={`最近 ${seconds} 秒的接口接收与发送速率`}
              onPointerMove={(e) => {
                const box = e.currentTarget.getBoundingClientRect();
                setHover((e.clientX - box.left) / box.width);
              }}
              viewBox="0 0 600 156"
              preserveAspectRatio="none"
            >
              {[0, 1, 2, 3, 4].map((n) => (
                <g key={n} stroke="var(--divider)">
                  <path d={`M0 ${n * 36 + 6}H600`} vectorEffect="non-scaling-stroke" />
                  <path d={`M${n * 150} 6V150`} vectorEffect="non-scaling-stroke" />
                </g>
              ))}
              {(["rx", "tx"] as const).map((k, i) => {
                const color = i ? "var(--upload)" : "var(--plot)";
                const path = curve(
                  seq.map((v) => 150 - (v[k] / max) * 144),
                  600,
                );
                return (
                  <g key={k}>
                    <defs>
                      <linearGradient id={"traffic-" + k} x2="0" y2="1">
                        <stop stopColor={color} stopOpacity=".36" />
                        <stop offset="1" stopColor={color} stopOpacity=".035" />
                      </linearGradient>
                    </defs>
                    {seq.length > 1 && (
                      <>
                        <path
                          fill={"url(#traffic-" + k + ")"}
                          d={path + " L600 150 H0 Z"}
                        />
                        <path
                          d={path}
                          stroke={color}
                          strokeWidth="2.5"
                          fill="none"
                          vectorEffect="non-scaling-stroke"
                        />
                      </>
                    )}
                  </g>
                );
              })}
              {hoveredIndex !== null && (
                <path d={`M${x(hoveredIndex, 600)} 6V150`} stroke="var(--muted)" strokeDasharray="4 3" vectorEffect="non-scaling-stroke" />
              )}
            </svg>
            {seq.length < 2 && (
              <span className="chart-wait" role="status">等待流量采样…</span>
            )}
            {hoveredIndex !== null && (
              <div
                className="traffic-tip"
                style={x(hoveredIndex, 1) < 0.5 ? { right: 0 } : { left: 0 }}
              >
                {stamp(windowSamples[hoveredIndex + 1].time)}
                <br />
                接收 {fmt(seq[hoveredIndex].rx)}/s
                <br />
                发送 {fmt(seq[hoveredIndex].tx)}/s
              </div>
            )}
          </div>
          <small
            className="timeline"
            title={"非回环接口汇总 · 最近 " + seq.length + " 次采样"}
          >
            {seq.length < 2
              ? "接收与发送速率"
              : Array.from({ length: 5 }, (_, n) => {
                  const elapsed = Math.round(
                    ((s.time - windowSamples[1].time) * (4 - n)) / 4000,
                  );
                  return (
                    <time key={n} title={stamp(s.time - elapsed * 1000)}>
                      {n === 4 ? "最新" : "−" + elapsed + "s"}
                    </time>
                  );
                })}
          </small>
        </Panel>
        <Panel title="服务状态">
          <ul className="card-grid facts service-facts">
            <Fact title="异地组网" icon={Network}>
              <Badge>{meshState(mesh?.BackendState)}</Badge>
            </Fact>
            <Fact title="Mihomo" icon={Globe2}>
              {proxy?.disabled ? <Badge tone="neutral">未启用</Badge> : proxy?.Version || <Badge>未连接</Badge>}
            </Fact>
            <Fact title="TUN 设备" icon={Cable}>
              <Badge>{s.tun ? "已检测" : "未检测"}</Badge>
            </Fact>
            <Fact title="平均负载" icon={Gauge}>{s.load?.join(" / ") || "无数据"}</Fact>
            <Fact title="温度" icon={Thermometer}>
              {s.temperature ? (
                s.temperature.toFixed(1) + " °C"
              ) : (
                <Badge tone="neutral">未检测</Badge>
              )}
            </Fact>
            <Fact title="IPv4 转发" icon={Waypoints}>
              <Badge>{s.forward ? "已开启" : "关闭"}</Badge>
            </Fact>
          </ul>
        </Panel>
      </div>
      <Panel title="网络接口">
        {s.interfaces?.length ? (
          <div className="interfaces" tabIndex={0}>
            <DataTable
              headers="接口|状态|IP 地址|MAC 地址|累计接收|累计发送"
              icons={{ 累计接收: ArrowDownLeft, 累计发送: ArrowUpRight }}
            >
              {s.interfaces.map((v: Data) => (
                <tr key={v.name}>
                  <th scope="row">
                    {v.name}
                    {!!v.errors && (
                      <div>
                        <Badge tone="danger">收发错误 {v.errors} 次</Badge>
                      </div>
                    )}
                  </th>
                  <td>
                    <div className="interface-status">
                      <Badge>{v.up ? "已启用" : "已停用"}</Badge>
                      {v.forward && <Badge>转发开启</Badge>}
                    </div>
                  </td>
                  <td>
                    {v.ips?.[0] || "—"}
                    {v.ips?.length > 1 && (
                      <details className="more-ip">
                        <summary>另 {v.ips.length - 1} 个地址</summary>
                        {v.ips.slice(1).map((ip: string) => (
                          <div key={ip}>{ip}</div>
                        ))}
                      </details>
                    )}
                  </td>
                  <td>{v.mac || "—"}</td>
                  <td>{fmt(v.rx)}</td>
                  <td>{fmt(v.tx)}</td>
                </tr>
              ))}
            </DataTable>
          </div>
        ) : (
          "无非回环接口"
        )}
      </Panel>
    </>
  );
}
function Setup({
  net,
  open,
  go,
}: {
  net?: Data;
  open: boolean;
  go: (page: number) => void;
}) {
  const [step, next] = useState(0);
  const gw = net?.routes?.find((v: Data) => v.dst === "default");
  return (
    <details className="panel onboarding" open={open}>
      <summary>首次配置向导</summary>
      <h3>
        {step + 1} / 3　
        {["检查设备与网关", "选择管理入口", "选择要配置的功能"][step]}
      </h3>
      {step === 0 ? (
        <>
          <Preflight read={api} />
          <Line title="系统" value={net?.kernel || "检测中…"} />
          <Line
            title="TUN 设备"
            value={<Badge>{net?.tun ? "已检测" : "未检测到"}</Badge>}
          />
          {net?.interfaces?.map((x: Data) => (
            <Line key={x.name} title={x.name} value={x.ips?.join(" · ")} />
          ))}
          <Line
            title="默认网关"
            value={gw?.gateway || <Badge>未检测到，请核对路由</Badge>}
          />
          <p>
            请确认以上地址与实际网络一致。后续配置旁路时需要固定网关设备的 LAN
            地址。
          </p>
          <B onClick={() => next(1)}>已核对，继续</B>
        </>
      ) : step === 1 ? (
        <>
          <p>
            当前访问地址为 {location.origin}
            。可以保留本机入口，也可以从系统设置中使用证书和可信网段启用 HTTPS。
          </p>
          <div className="actions">
            <B onClick={() => next(2)}>保留现有入口</B>
            <B variant="outline" onClick={() => go(9)}>
              配置 HTTPS
            </B>
          </div>
        </>
      ) : (
        <>
          <p>不配置时沿用本机网络。只需组网，登录 Tailscale 即可。只需代理，导入节点并启用代理即可。两项可以同时使用。</p>
          <div className="actions">
            {["异地组网", "导入代理节点", "显式代理", "旁路与 DNS"].map((v, i) => (
              <B key={v} onClick={() => go([1, 4, 2, 5][i])}>
                {v}
              </B>
            ))}
            <B variant="outline" onClick={(event) => event.currentTarget.closest("details")?.removeAttribute("open")}>暂不配置</B>
          </div>
        </>
      )}
      {step > 0 && (
        <B variant="outline" onClick={() => next(step - 1)}>
          上一步
        </B>
      )}
    </details>
  );
}
function useAppearance() {
  const [dark, setDark] = useState(() => preferredTheme === "dark");
  useLayoutEffect(() => {
    document.documentElement.dataset.theme = dark ? "dark" : "light";
    return () => {
      document.documentElement.dataset.theme = preferredTheme ?? "dark";
    };
  }, [dark]);
  function choose(next: boolean) {
    const mode = next ? "dark" : "light";
    preferredTheme = mode;
    setDark(next);
    try {
      localStorage.setItem("gw560-theme", mode);
    } catch {
      /* Storage can be disabled. */
    }
  }
  return { dark, choose };
}
function ThemeSwitch({ dark, choose }: ReturnType<typeof useAppearance>) {
  return (
    <div className="themes" role="group" aria-label="外观">
      <button
        title="浅色"
        aria-label="浅色"
        aria-pressed={!dark}
        onClick={() => choose(false)}
      >
        <Sun />
        <span>浅色</span>
      </button>
      <button
        title="深色"
        aria-label="深色"
        aria-pressed={dark}
        onClick={() => choose(true)}
      >
        <Moon />
        <span>深色</span>
      </button>
    </div>
  );
}
function Console({ user }: { user: Data }) {
  const appearance = useAppearance();
  const [connectionOpen, editConnection] = useState(false);
  const [policyOpen, editPolicy] = useState(false);
  const [suggestedSubnet, suggestSubnet] = useState("");
  const proxyPlan = useRef<string | undefined>(undefined);
  const [proxyOpen, editProxy] = useState(false);
  const [secondsShown, setSecondsShown] = useState(60);
  const connection = useRef<HTMLFormElement>(null);
  type PolicyDraft = Omit<MeshDraft, "Routes"> & { Routes?: string };
  const [policyDraft, importPolicy] = useState<PolicyDraft | null>();
  function loadPolicy(value?: MeshDraft | null) {
    importPolicy(value ? { ...value, Routes: value.Routes?.join(",") } : null);
  }
  const [profile, setProfile] = useState<Data | null>(null);
  const [profileError, setProfileError] = useState("");
  const [dirty, setDirty] = useState(false);
  const drafts = useRef<SiteDrafts>({});
  const saving = useRef(false);
  const [saved, setSaved] = useState(false);
  const [page, setPage] = useState(currentPage),
    [compactNav, setCompactNav] = useState(false),
    [menu, toggle] = useState(false),
    [samples, record] = useState<Data[]>([]),
    [data, set] = useState<Data>({}),
    [notice, say] = useState(""),
    [failed, markFailed] = useState(false),
    [busy, wait] = useState(false),
    [result, show] = useState<{
      title: string;
      body: ReactNode;
      wide?: boolean;
    } | null>(null),
    [tick, reload] = useState(0),
    [fault, fail] = useState("");
  const [dns, setDNS] = useState<Data>();
  const [probing, setProbing] = useState(false);
  const dnsBusy = useRef(false);
  async function checkDNS(manual = false) {
    if (dnsBusy.current) return;
    dnsBusy.current = true;
    setProbing(true);
    try {
      setDNS(await api("system/resolvers", manual ? {} : undefined));
    } catch {
      setDNS({ error: true });
    } finally {
      dnsBusy.current = false;
      setProbing(false);
    }
  }
  useEffect(() => {
    checkDNS();
    const timer = window.setInterval(() => {
      if (!document.hidden) checkDNS();
    }, 60000);
    return () => clearInterval(timer);
  }, []);
  const dnsWarning =
    dns &&
    (dns.error || !dns.Servers?.length || dns.Servers.some((v: Data) => !v.OK));
  const section = sections.find((s) => s.children.includes(page))!;
  const scene = pages[section.children[0]].href.slice(1);
  function go(i: number) {
    if (currentPage() !== i) history.pushState(null, "", pages[i].href);
    setSaved(false);
    setPage(i);
    toggle(false);
    show(null);
    say("");
    window.scrollTo(0, 0);
  }
  useEffect(() => {
    function navigate() {
      go(currentPage());
    }
    function warn(e: BeforeUnloadEvent) {
      if (Object.keys(drafts.current).length) {
        e.preventDefault();
        e.returnValue = true;
      }
    }
    window.addEventListener("hashchange", navigate);
    window.addEventListener("beforeunload", warn);
    return () => {
      window.removeEventListener("hashchange", navigate);
      window.removeEventListener("beforeunload", warn);
    };
  }, []);
  useEffect(() => {
    if (!saved) return;
    const id = window.setTimeout(() => setSaved(false), 2200);
    return () => clearTimeout(id);
  }, [saved]);
  useEffect(() => {
    suggestSubnet("");
    if (page !== 1 || !policyOpen) return;
    let open = true;
    api("system/address").then((info) => {
      if (open && info.address && info.network && !info.reason)
        suggestSubnet(info.network);
    }).catch(() => {});
    return () => { open = false; };
  }, [page, policyOpen]);
  function restoreProfile(value: Data | null) {
    setProfile(value);
    importPolicy(undefined);
    setDirty(false);
  }
  useEffect(() => {
    restoreProfile(null);
    editConnection(false);
    editPolicy(false);
    editProxy(false);
    setProfileError("");
    if (page !== 1 || user.Role !== "admin") return;
    let live = true;
    api("mesh/profile").then(
      (value) => {
        if (live) restoreProfile(value);
      },
      (e) => {
        if (live) setProfileError(e.message);
      },
    );
    return () => {
      live = false;
    };
  }, [page, user.Role]);
  const light = !!data.change?.light;
  const admin = user.Role === "admin",
    c = data.change,
    p = c?.proxy?.settings || {},
    mesh = data.mesh,
    net = data.net;
  useEffect(() => {
    let live = true;
    const poll = async () => {
      try {
        const s = await api("system/status");
        if (live) {
          record((a) => [...a.slice(-60), s]);
          fail("");
        }
      } catch {
        if (live) fail("控制台离线，正在重试。以下为上次采样。");
      }
    };
    poll();
    const stream = new EventSource("/api/v1/events");
    let last = 0;
    stream.addEventListener("metrics", (e) => {
      const v = JSON.parse((e as MessageEvent).data);
      last = Date.now();
      if (live) {
        record((a) =>
          a.at(-1)?.time >= v.time - 500 ? a : [...a.slice(-60), v],
        );
        fail("");
      }
    });
    const id = setInterval(() => {
      if (Date.now() - last > (light ? 15000 : 7500)) poll();
    }, light ? 10000 : 4000);
    return () => {
      live = false;
      stream.close();
      clearInterval(id);
    };
  }, [light]);
  useEffect(() => {
    let live = true;
    const paths: Data = {
      ...([5,9].includes(page) ? { hardware: "system/hardware" } : {}),
      change: "changes/current",
      mesh: "mesh/status",
      proxy: "proxy/status",
      ...([0, 5].includes(page)
        ? { net: "system/interfaces", ...(page === 5 ? {hostIP: "system/address"} : {}) }
        : page === 4
          ? { subs: "subscriptions", groups: "proxy/groups" }
          : page === 7
            ? { components: "components" }
            : page === 8
              ? { logs: "logs", serviceLogs: "logs/services" }
              : page === 9
                ? {
                    users: "users",
                    sessions: "auth/sessions",
                    access: "system/access",
                  }
                : page === 2
                  ? { traffic: "proxy/traffic", groups: "proxy/groups" }
                  : {}),
    };
    async function load() {
      let proxyDisabled = false;
      for (const k in paths) {
        if (!live) return;
        try {
          if (proxyDisabled && paths[k].startsWith("proxy/")) {
            if (!saving.current) set((d) => ({ ...d, [k]: k === "proxy" ? { disabled: true } : null }));
            continue;
          }
          const v = await api(paths[k]);
          if (k === "change") {
            proxyDisabled = !v.proxy?.settings?.Enabled && v.status !== "awaiting_confirm";
          }
          if (live && !saving.current) set((d) => ({ ...d, [k]: v }));
        } catch {
          if (live && !saving.current) set((d) => ({ ...d, [k]: null }));
        }
      }
    }
    load();
    const id = setInterval(
      load,
      data.change?.status === "awaiting_confirm" ? 4000 : light ? 15000 : [1, 2, 5].includes(page) ? 4000 : 15000,
    );
    return () => {
      live = false;
      clearInterval(id);
    };
  }, [page, tick, data.change?.status, light]);
  async function run(path: string, b: Data = {}, method = "POST", file = "") {
    if (saving.current) return;
    const subscription = /^subscriptions\/[^/]+\/(refresh|previous|cached)$/.test(path);
    const kind = subscription ? "proxy" : path === "changes/plan" ? b.Settings?.Kind : "";
    const quick = ["mesh", "meshproxy", "proxy", "network", "performance", "address"].includes(kind);
    saving.current = quick;
    setSaved(false);
    wait(true);
    markFailed(false);
    show(null);
    say("");
    try {
      let d = await api(
        path,
        {
          ...b,
          Timeout: 120,
          RequireSSH: false,
          expected_revision: c?.revision || 0,
        },
        method,
      );
      if (d?.job) {
        const id = d.job;
        const maxPolls = path.endsWith("/update") ? 370 : 130;
        for (let n = 0; n < maxPolls; n++) {
          await new Promise((r) => setTimeout(r, 1000));
          const j = await api("jobs/" + id);
          if (j.state === "failed") throw Error(j.result || "任务失败");
          if (j.state === "done") {
            d = j.result;
            break;
          }
        }
        if (d?.job) throw Error("任务仍在执行，请查看服务状态");
      }
      // Only advance the specific edit returned by this request, never a polled change.
      if (
        quick &&
        d?.status === "validated" &&
        d.id &&
        d.digest &&
        d.revision === (c?.revision ?? 0) &&
        !d.requireSSH &&
        d.after?.settings?.Kind === kind
      ) {
        const base = "changes/" + encodeURIComponent(d.id) + "/";
        const token = { expected_revision: d.revision, Digest: d.digest };
        const applied = await api(base + "apply", token);
        d =
          applied.status === "awaiting_confirm" &&
          !applied.requireSSH &&
          (kind !== "address" || d.before?.settings?.LAN === d.after.settings.LAN) &&
          applied.id === d.id &&
          applied.digest === d.digest &&
          applied.revision === d.revision
            ? await api(base + "confirm", token)
            : applied;
      }
      if (path === "auth/logout") {
        history.replaceState(null, "", location.pathname + location.search);
        location.reload();
        return;
      }
      if (path === "mesh/connect" && connection.current) {
        const secret = connection.current.elements.namedItem(
          "Key",
        ) as HTMLInputElement;
        secret.value = "";
      }
      if (
        path === "changes/plan" &&
        b.Settings?.Kind === "proxy" &&
        !b.Settings.Edit
      ) {
        proxyPlan.current = d?.id;
      }
      if (d?.status === "committed" && d.id && d.id === proxyPlan.current) {
        editProxy(false);
        proxyPlan.current = undefined;
      }
      if (d?.status === "committed" && d.after?.settings?.Kind === "mesh") {
        if (!differs(d.after.settings, meshForm)) {
          editPolicy(false);
          importPolicy(null);
        }
        set((old) => ({
          ...old,
          mesh: { ...old.mesh, Settings: d.after.settings },
        }));
      }
      if (path === "mesh/profile") {
        setProfile(d);
        if (method === "DELETE") importPolicy(null);
        setDirty(false);
        editConnection(false);
        say(
          method === "DELETE"
            ? "已删除保存的组网配置，当前连接不变"
            : "已保存组网配置",
        );
      } else if (path === "system/site") say("已保存站点设置");
      else if (d?.tested)
        say(
          "测试通过 · " +
            d.nodes +
            " 个节点 · " +
            d.groups +
            " 个分组 · " +
            d.rules +
            " 条规则，缓存未修改",
        );
      else if (file) {
        save(d, file);
        say("已生成导出文件，请查看浏览器下载列表。");
      } else if (d?.digest && d?.status) {
        set((old) => ({ ...old, change: d }));
        if (quick && d.status === "committed") setSaved(true);
        else
          say(
            (
              {
                validated: "",
                committed: "变更已确认",
                rolled_back: "已撤销",
                awaiting_confirm: "",
              } as Data
            )[d.status] ?? d.status,
          );
      } else if (d?.AuthURL) {
        show({
          title: "组网认证",
          body: (
            <a href={d.AuthURL} target="_blank" rel="noreferrer">
              打开认证页面
            </a>
          ),
        });
      } else if (d?.blocked) {
        show({
          title: "配置检查未通过",
          wide: true,
          body: (
            <pre>
              {[d.blocked, d.rules, d.dnsmasq].filter(Boolean).join("\n")}
            </pre>
          ),
        });
      } else if (path === "mesh/diagnostics") {
        show({
          title: "网络诊断结果",
          wide: true,
          body: <pre>{String(d ?? "").trim() || "未返回诊断信息"}</pre>,
        });
      } else if (path === "components/check" && Array.isArray(d)) {
        show({
          title: "上游版本检查",
          wide: true,
          body: d.length
            ? d.map((r) => (
                <Line
                  key={r.name}
                  title={r.name}
                  value={[r.tag, r.status].filter(Boolean).join("　")}
                />
              ))
            : "暂无版本信息",
        });
      } else if (Array.isArray(d?.subscriptions)) {
        show({
          title: "订阅恢复预览",
          body: <>将追加停用的订阅　{d.subscriptions.join("、") || "无"}</>,
        });
      } else say("操作已完成");
      reload((t) => t + 1);
      return d ?? true;
    } catch (e: any) {
      markFailed(true);
      say(subscription ? "订阅应用失败，" + e.message : e.message);
      reload((t) => t + 1);
    } finally {
      saving.current = false;
      wait(false);
    }
  }
  const form =
    (handler: (v: any, f: HTMLFormElement) => void) =>
    (e: FormEvent<HTMLFormElement>) => {
      e.preventDefault();
      handler(
        Object.fromEntries(new FormData(e.currentTarget)),
        e.currentTarget,
      );
    };
  const plan = (s: Data) => run("changes/plan", { Settings: s });
  const tx = (op: string) =>
    run("changes/" + c.id + "/" + op, { Digest: c.digest });
  // The agent retains expired previews until a new plan replaces them.
  // Never unlock an applied change before the agent finishes rollback.
  const expiredPreview =
    c?.status === "validated" &&
    c.deadline > 0 &&
    c.deadline * 1000 <= (samples.at(-1)?.time ?? Date.now());
  const pending =
    c &&
    !expiredPreview &&
    [
      "validated",
      "awaiting_confirm",
      "rollback_failed",
      "applying",
      "rolling_back",
    ].includes(c.status);
  // Connected devices use live routes unless the user explicitly edits/imports them.
  const fallback = mesh?.BackendState === "Running" ? null : profile?.Policy;
  const imported = policyDraft !== undefined ? policyDraft : fallback
    ? { ...fallback, Routes: fallback.Routes?.join(",") } : null;
  const onImport: React.ComponentProps<typeof MeshImport>["onPolicy"] = (
    value,
    mode,
  ) => {
    if (mode === "reset") {
      restoreProfile(profile);
      return;
    }
    if (mode === "replace") setDirty(true);
    if (mode === "replace") editConnection(true);
    if (value) editPolicy(true);
    if (mode === "routes")
      importPolicy({
        ...imported,
        Routes: value?.Routes?.join(","),
      });
    else loadPolicy(value);
  };
  function saveProfile(v: Data, draft?: MeshDraft) {
    const Policy = draft !== undefined ? (Object.keys(draft).length ? draft : undefined) : imported
      ? {
          ...imported,
          Routes:
            imported.Routes === undefined ? undefined : split(imported.Routes),
        }
      : undefined;
    return run(
      "mesh/profile",
      {
        Profile: {
          Revision: profile?.Revision,
          Server: v.Server,
          Hostname: v.Hostname,
          Tags: split(v.Tags),
          Force: !!v.Force,
          Policy,
        },
        Key: v.Key,
        UseSavedKey: !v.Key && !!v.Reuse,
      },
      "PUT",
    );
  }
  async function connectMesh(saveFirst = false, command?: MeshCommand) {
    if (!connection.current || !mesh?.Managed) return;
    const v: Data = command?.connection ?? Object.fromEntries(new FormData(connection.current));
    const server = v.Server.trim().replace(/\/$/, "");
    const approve = server && server !== mesh.AuthorizedServer;
    if (mesh.ControlPinned && server !== mesh.AuthorizedServer) {
      markFailed(true);
      say("设备已锁定其他控制面，请核对接入命令");
      return;
    }
    if (
      command || (!approve && !v.Force && (mesh.BackendState !== "Running" || (profile?.Server ?? "") === server)) || confirm(
        (approve ? "确认授权并连接 " : "即将连接 ") +
          (server || "官方 Tailscale") +
          "。" + (approve ? "请确认此地址可信，预授权密钥将发送给该控制面。" : "") +
          (v.Force ? "将强制重新认证。" : "") +
          (mesh.BackendState === "Running" ? "可能中断当前组网连接。" : ""),
      )
    ) {
      const saved = saveFirst ? await saveProfile(v, command?.policy) : profile;
      if (saveFirst && !saved?.Revision) return;
      if (command) {
        loadPolicy(saved.Policy);
        editPolicy(!!saved.Policy);
      }
      const connected = await run("mesh/connect", {
        Server: server,
        AuthorizeServer: approve ? server : undefined,
        Key: saveFirst ? "" : v.Key,
        Hostname: v.Hostname,
        Settings: { Tags: split(v.Tags) },
        Force: !!v.Force,
        Confirm: "mesh/connect",
        UseSavedKey: saveFirst ? saved.HasKey : !v.Key && !!v.Reuse,
        Profile: { Revision: saved?.Revision },
      });
      if (connected?.BackendState === "Running") {
        if (saveFirst && policyOpen) loadPolicy(saved.Policy);
        say("已连接");
      }
    }
  }
  const live = mesh?.Settings;
  // A suggestion belongs only to the open editor, never the saved login profile.
  const suggested = policyOpen && live && !live.Routes?.length &&
    imported?.Routes === undefined ? suggestedSubnet : "";
  const routeText = imported?.Routes ?? (live?.Routes?.join(",") || suggested);
  const meshForm: Data = {
    ...live,
    ...imported,
    Routes: split(routeText),
  };
  const meshReady = !!live && mesh?.BackendState === "Running" && !pending;
  const routeKey = (v: Data) => [...(v?.Routes || [])].sort().join(",");
  function differs(a: Data, b: Data) {
    return (
      routeKey(a) !== routeKey(b) ||
      ["Exit", "AcceptDNS", "AcceptRoutes"].some((k) => !!a[k] !== !!b[k])
    );
  }
  const policyDiff = live && differs(live, meshForm);
  const blockedExit = !!(
    meshForm.Exit &&
    !live?.Exit &&
    mesh?.ExitChecks?.length
  );
  function saveMesh(current = live, desired = meshForm) {
    const target = {
      Kind: "mesh",
      Routes: desired.Routes ?? [],
      Exit: !!desired.Exit,
      AcceptDNS: !!desired.AcceptDNS,
      AcceptRoutes: !!desired.AcceptRoutes,
    };
    if (differs(current, target)) return plan(target);
  }
  const nodes: Data = data.groups?.Proxies || {};
  function pageBody() {
    switch (page) {
      case 10:
      case 11:
        return c?.proxy ? (
          <SiteList
            direct={page === 11}
            proxy={c.proxy}
            change={c}
            drafts={drafts.current}
            plan={plan}
            review={false}
          />
        ) : (
          <p>
            {c === null ? "无法读取站点列表，正在重试…" : "正在读取站点列表…"}
          </p>
        );
      case 0:
        return samples.length ? (
          <>
            <Overview
              seconds={secondsShown}
              samples={samples}
              mesh={mesh}
              proxy={data.proxy}
            />
            {admin && <Setup net={net} open={!!user.first} go={go} />}
          </>
        ) : (
          <span role="status" className="reading">
            正在读取系统资源…
          </span>
        );
      case 1:
        if (admin && !profile)
          return (
            <Panel key="loading-profile" title="Tailscale 与 560Mesh">
              {profileError ? (
                <p role="alert">{profileError}，请刷新后重试</p>
              ) : (
                "正在读取组网配置…"
              )}
            </Panel>
          );
        return (
          <>
            <Summary
              name="mesh-facts"
              rows={[
                [
                  "连接状态",
                  <Badge>{meshState(mesh?.BackendState)}</Badge>,
                  "Tailscale",
                ],
                [
                  "组网 IP",
                  mesh?.TailscaleIPs?.[0],
                  mesh?.TailscaleIPs?.slice(1).join(" · "),
                ],
                [
                  "路由通告",
                  <Badge
                    tone={
                      mesh?.BackendState === "Running" &&
                      (!mesh?.Approval || mesh.Approval === "未申请子网或出口")
                        ? "neutral"
                        : undefined
                    }
                  >
                    {mesh?.Approval?.split("，")[0]?.replace(
                      "本机已配置通告",
                      "已通告",
                    ) || (mesh?.BackendState === "Running" ? "未通告" : "未知")}
                  </Badge>,
                ],
                [
                  "出口节点",
                  <Badge
                    tone={!live ? "warning" : live.Exit ? "ok" : "neutral"}
                  >
                    {live ? (live.Exit ? "已开启" : "未开启") : "未知"}
                  </Badge>,
                ],
              ]}
            />
            <div className="pair">
              <Panel
                title="连接配置"
                icon={PlugZap}
                art={connectionOpen ? undefined : "router"}
                action={
                  admin && (
                    <>
                      <EditToggle
                        label="连接配置"
                        open={connectionOpen}
                        set={editConnection}
                      />
                    </>
                  )
                }
              >
                {!mesh?.Managed && (
                  <p>可先保存。连接前需启动 Tailscale 并授权控制面。</p>
                )}
                <form
                  key={"connection-" + profile?.Revision}
                  ref={connection}
                  id="mesh-connection"
                  onChange={() => setDirty(true)}
                  autoComplete="off"
                  onSubmit={form((v) => mesh?.Managed ? connectMesh(true) : saveProfile(v))}
                >
                  {!connectionOpen && (
                    <>
                      <Line
                        title="控制面"
                        value={profile?.Server || (admin ? "Tailscale" : "—")}
                      />
                      {profile?.Hostname && (
                        <Line title="主机名" value={profile.Hostname} />
                      )}
                    </>
                  )}
                  <div className="edit-fields" hidden={!connectionOpen}>
                    <div className="fields">
                      <Field
                        label="控制面"
                        name="Server"
                        defaultValue={profile?.Server}
                        placeholder="留空使用 Tailscale"
                        required={false}
                      />

                      <Field
                        label="主机名"
                        name="Hostname"
                        defaultValue={profile?.Hostname}
                        required={false}
                      />
                      <Field
                        name="Tags"
                        defaultValue={profile?.Tags?.join(",")}
                        label="节点标签"
                        placeholder="tag:gateway"
                        required={false}
                      />
                      <Field
                        label="预授权密钥"
                        name="Key"
                        type="password"
                        placeholder={
                          profile?.HasKey
                            ? "已保存，可输入新密钥"
                            : "留空尝试交互认证"
                        }
                        autoComplete="new-password"
                        required={false}
                      />
                    </div>
                    <div className="fields">
                      {profile?.HasKey && (
                        <SwitchRow
                          name="Reuse"
                          label="留空沿用原密钥"
                          defaultChecked
                        />
                      )}
                      <SwitchRow
                        name="Force"
                        label="强制重新认证"
                        defaultChecked={profile?.Force}
                      />
                    </div>
                  </div>
                  {admin && (
                    <div role="status" className="profile-state">
                      <Badge
                        tone={
                          dirty
                            ? "warning"
                            : profile?.Revision
                              ? "ok"
                              : "neutral"
                        }
                      >
                        {dirty
                          ? "有未保存的修改"
                          : profile?.Revision
                            ? "组网配置已保存"
                            : "未保存"}
                      </Badge>
                    </div>
                  )}
                  <div className="actions connection-tools">
                    {!connectionOpen && (
                    <B
                      variant="outline"
                      type="button"
                      onClick={() => connectMesh()}
                      disabled={!mesh?.Managed}
                    >
                      连接
                    </B>)}
                    <B
                      type="button"
                      variant="outline"
                      data-action="check"
                      onClick={() => run("mesh/diagnostics", { Async: true })}
                    >
                      网络诊断
                    </B>
                    <details className="more-actions">
                      <summary>更多操作</summary>
                      <div className="actions">
                        {["disconnect", "logout"].map((v, i) => (
                          <B
                            key={v}
                            type="button"
                            variant="destructive"
                            disabled={!mesh?.Managed}
                            onClick={() => {
                              if (
                                confirm(
                                  i
                                    ? "注销将撤回子网和出口、关闭出口联动并清除节点身份。确认注销？"
                                    : "断开将撤回子网和出口、关闭出口联动，保留连接配置。确认断开？",
                                )
                              )
                                run("mesh/" + v, { Confirm: "mesh/" + v });
                            }}
                          >
                            {i ? "注销身份" : "断开"}
                          </B>
                        ))}
                        {profile?.Revision && (
                          <B
                            type="button"
                            variant="destructive"
                            onClick={() => {
                              if (
                                confirm(
                                  "删除已保存的组网配置、密钥和未保存的修改？当前连接和已应用的路由不受影响。",
                                )
                              )
                                run(
                                  "mesh/profile",
                                  { Profile: { Revision: profile.Revision } },
                                  "DELETE",
                                );
                            }}
                          >
                            删除配置
                          </B>
                        )}
                      </div>
                    </details>
                    {connectionOpen && (
                      <div className="edit-actions">
                        <B type="button" variant="outline" onClick={() => {
                          connection.current?.reset();
                          setDirty(false);
                          editConnection(false);
                        }}>取消</B>
                        <B form="mesh-connection" type="submit">
                          {mesh?.Managed ? "保存并连接" : "保存配置"}
                        </B>
                      </div>
                    )}
                  </div>
                </form>
              </Panel>
              <Panel
                title="子网与出口"
                icon={Route}
                action={
                  <>
                    <EditToggle
                      label="子网与出口"
                      open={policyOpen}
                      set={editPolicy}
                    />
                  </>
                }
              >
                <form
                  id="mesh-policy"
                  onSubmit={form(() => {
                    if (meshReady && !blockedExit) saveMesh();
                  })}
                >
                  <div className="edit-fields" hidden={!policyOpen}>
                    <Field
                      label="发布本地网段"
                      name="Routes"
                      placeholder="多个 CIDR 用逗号分隔"
                      required={false}
                      value={routeText}
                      onChange={(e: React.ChangeEvent<HTMLInputElement>) =>
                        importPolicy({ ...imported, Routes: e.target.value })
                      }
                    />
                    {suggested && <small>已按本机网段填写，保存后才通告。</small>}
                    <div className="policy-facts">
                      {[
                        ["Exit", "通告出口节点"],
                        ["AcceptRoutes", "接收远程路由"],
                        ["AcceptDNS", "接收尾网 DNS"],
                      ].map(([k, v]) => (
                        <SwitchRow
                          key={k}
                          name={k}
                          label={v}
                          checked={!!meshForm[k]}
                          onChange={(e) =>
                            importPolicy({ ...imported, [k]: e.target.checked })
                          }
                        />
                      ))}
                    </div>
                  </div>
                  <div className="policy-facts">
                    {!live && !policyOpen && (
                      <Line title="通告子网" value={<Badge>未连接</Badge>} />
                    )}
                    {live &&
                      (!live.Routes?.length ||
                        !live.Routes?.every(
                          (r: string) => mesh?.RouteStates?.[r],
                        )) && (
                        <Line
                          title="通告子网"
                          value={
                            live.Routes?.join("、") || (
                              <Badge tone="neutral">未通告</Badge>
                            )
                          }
                        />
                      )}
                    {!policyOpen && live && (
                      <>
                        <Line title="接收远程路由" value={live.AcceptRoutes ? "开启" : "关闭"} />
                        <Line title="接收尾网 DNS" value={live.AcceptDNS ? "开启" : "关闭"} />
                      </>
                    )}
                    {Object.entries(mesh?.RouteStates || {}).map(
                      ([r, state]) => (
                        <Line
                          key={r}
                          title={r === "出口节点" ? "出口审批" : r}
                          value={<Badge>{String(state)}</Badge>}
                        />
                      ),
                    )}
                  </div>
                  {mesh?.ExitChecks?.length > 0 && !blockedExit && (
                    <p className="alert">
                      出口节点　{mesh.ExitChecks.join(" · ")}
                    </p>
                  )}
                  {imported && (!live || policyDiff) && (
                    <p role="status">
                      <Badge tone="warning">路由待应用</Badge>{" "}
                      {!live ? "连接后可保存路由" : "保存后生效"}
                    </p>
                  )}
                  {blockedExit && (
                    <p className="alert">
                      出口不可用，请关闭出口通告后保存。
                      {mesh.ExitChecks.join(" · ")}
                    </p>
                  )}
                  {policyOpen && meshForm.Exit && live && !live.Exit && !mesh.IPv6Ready && !blockedExit && (
                    <small>启用出口将同时开启 IPv6 转发。</small>
                  )}
                  {policyOpen && (
                    <div className="edit-actions">
                      <B type="button" variant="outline" onClick={() => {
                        importPolicy(undefined);
                        editPolicy(false);
                      }}>取消</B>
                      <B type="submit" form="mesh-policy" disabled={!meshReady || blockedExit || !policyDiff}>保存并生效</B>
                    </div>
                  )}
                </form>
              </Panel>
            </div>{" "}
            {mesh?.BackendState === "Running" && (
              <Panel title="远程子网" icon={Network}>
                {!mesh.Settings?.AcceptRoutes && mesh.Settings && (
                  <p className="hint">请在「子网与出口」开启接收远程路由。</p>
                )}
                {!mesh.RemoteSubnets?.length && (
                  <p className="hint">未收到远端 IPv4 子网。请检查异地网关是否在线、已发布网段，并在控制面核对审批和访问权限。</p>
                )}
                {mesh.RemoteSubnets?.map((r: Data) => (
                  <Line key={r.CIDR + r.Peer} title={<span className="remote-cidr">{r.CIDR}</span>} value={
                    <span className="actions">
                      {r.Node || r.Peer}
                      <Badge tone={r.Online ? "ok" : "neutral"}>{r.Online ? "在线" : "离线"}</Badge>
                      <Badge tone={r.State === "路由已安装" ? "ok" : "warning"}>{r.State}</Badge>
                      <B type="button" variant="outline" data-action="check" disabled={busy || !r.Online || !r.Peer}
                         onClick={() => run("mesh/diagnostics", { Async: true, Peer: r.Peer })}>测节点延迟</B>
                    </span>
                  } />
                ))}
                <small>整段接管时，允许转发的设备可通过网关访问已接收的私有子网。远端看到的是网关的组网地址。出口联动仅用于公网代理。</small>
              </Panel>
            )}
            {c?.link && (
              <MeshExit
                history={
                  <>
                    {" "}
                    {mesh?.History?.length > 0 && (
                      <details>
                        <summary>路由与出口记录</summary>
                        {[...mesh.History]
                          .reverse()
                          .map((e: Data, i: number) => (
                            <Line
                              key={i}
                              title={
                                new Date(e.Time * 1000).toLocaleString() +
                                " · " +
                                e.Route
                              }
                              value={<Badge>{e.Status}</Badge>}
                            />
                          ))}
                      </details>
                    )}
                  </>
                }
                key={c.revision}
                link={c.link}
                proxy={c.proxy}
                mesh={mesh}
                busy={busy || !!pending}
                plan={plan}
                fmt={fmt}
              />
            )}
          </>
        );
      case 2:
        return (
          <>
            <Summary
              rows={[
                ["运行版本", data.proxy?.disabled ? "未启用" : data.proxy?.Version, "Mihomo"],
                ["配置节点", c?.proxy?.nodes],
                ["当前连接", data.traffic?.count],
                [
                  "下载 / 上传",
                  data.traffic
                    ? fmt(data.traffic.down) + " / " + fmt(data.traffic.up)
                    : "—",
                ],
              ]}
            />
            <div className="pair">
              <Panel
                title="显式代理"
                icon={Globe2}
                action={
                  <EditToggle
                    label="显式代理"
                    open={proxyOpen}
                    set={editProxy}
                  />
                }
              >
                <Line
                  title="已确认入口"
                  value={
                    p.Enabled ? (
                      (p.LAN || "127.0.0.1") + ":" + p.Port
                    ) : (
                      <Badge>关闭</Badge>
                    )
                  }
                />{" "}
                {!proxyOpen && (
                  <Line
                    title="分流模式"
                    value={
                      p.Enabled
                        ? p.Mode === "rule"
                          ? "按规则分流"
                          : p.Mode === "direct"
                            ? "直连"
                            : "全局代理"
                        : "—"
                    }
                  />
                )}
                {!proxyOpen && p.Enabled && (
                  <>
                    <Line title="局域网访问" value={p.LAN ? "开启" : "关闭"} />
                    {!!p.ControllerPort && <Line title="控制器端口" value={p.ControllerPort} />}
                    {!!p.TProxyPort && <Line title="透明代理端口" value={p.TProxyPort} />}
                    {!!p.ProxyDNS && !!p.DNSPort && <Line title="内核 DNS 端口" value={p.DNSPort} />}
                  </>
                )}
                <div hidden={!proxyOpen}>
                  <form
                    key={c?.revision}
                    onSubmit={form((v) =>
                      plan({
                        ...v,
                        Kind: "proxy",
                        Port: Number(v.Port),
                        ControllerPort: Number(v.ControllerPort),
                        TProxyPort: Number(v.TProxyPort),
                        DNSPort: Number(v.DNSPort),
                        Enabled: true,
                        Devices: split(v.Devices),
                      }),
                    )}
                  >
                    <div className="fields">
                      <label>
                        模式
                        <select name="Mode" defaultValue={p.Mode || "rule"}>
                          <option value="rule">按规则分流</option>
                          <option value="direct">直连</option>
                          <option value="global">全局 · 仅代理入口</option>
                        </select>
                      </label>
                      <Field
                        label="HTTP / SOCKS 端口"
                        name="Port"
                        type="number"
                        defaultValue={p.Port || 7890}
                      />
                    </div>

                    <div className="fields fields-4">
                      {[
                        ["ControllerPort", "控制器端口", 9090],
                        ["TProxyPort", "透明代理端口", 7893],
                        ["DNSPort", "内核 DNS 端口", 1053],
                      ].map(([k, title, v]) => (
                        <label key={k}>
                          {title}
                          <input
                            type="number"
                            name={String(k)}
                            min={1024}
                            max={65535}
                            defaultValue={p[k] || v}
                            required
                          />
                        </label>
                      ))}
                      <label>
                        内核 DNS 上游（IPv4）
                        <input
                          name="ProxyDNS"
                          defaultValue={p.ProxyDNS}
                          placeholder="留空关闭内核 DNS"
                        />
                      </label>
                    </div>
                    <details className="yaml-import">
                      <summary>导入代理配置 · YAML</summary>
                      <label>
                        配置文件
                        <input
                          type="file"
                          accept=".yaml,.yml"
                          onChange={async (e) => {
                            const f = e.target.files?.[0],
                              form = e.target.form!;
                            if (f && f.size <= 1048576)
                              (
                                form.elements.namedItem(
                                  "YAML",
                                ) as HTMLTextAreaElement
                              ).value = await f.text();
                            else if (f) {
                              markFailed(true);
                              say("文件不能超过 1 MiB");
                            }
                          }}
                        />
                      </label>
                      <textarea
                        name="YAML"
                        aria-label="YAML 配置内容"
                        rows={7}
                        placeholder={
                          "支持节点、已登记的 provider、分组和规则，留空沿用上次配置。\n直连示例\nproxies: []\nrules: ['MATCH,DIRECT']"
                        }
                      />
                    </details>
                    <details>
                      <summary>局域网访问与认证</summary>
                      <div className="fields">
                        <LAN p={p} />
                        <Field
                          label="用户 gateway 的密码"
                          type="password"
                          required={false}
                          name="Password"
                          placeholder="16–96 位英文、数字或 _@.+-"
                        />
                      </div>
                    </details>
                    <small>启动检测失败将自动回滚</small>
                    <div className="edit-footer">
                      <B
                        variant="destructive"
                        type="button"
                        disabled={!p.Enabled}
                        onClick={() => plan({ Kind: "proxy", Enabled: false })}
                      >
                        停用代理
                      </B>
                      <div className="edit-actions">
                        <B type="button" variant="outline" onClick={e => {
                          e.currentTarget.form?.reset();
                          editProxy(false);
                        }}>取消</B>
                        <B>{p.Enabled ? "保存并生效" : "保存并启用"}</B>
                      </div>
                    </div>
                  </form>
                </div>
              </Panel>
              {c?.proxy && (
                <Routing
                  key={c.revision}
                  proxy={c.proxy}
                  review={false}
                  groups={nodes}
                  events={c.switches}
                  plan={plan}
                  busy={busy || !!pending}
                  addresses={[
                    ...(c.link?.settings?.Devices || []),
                    ...(c.network?.settings?.Devices || []),
                    ...(c.meters || []).map((m: Data) => m.IP),
                  ]}
                />
              )}
            </div>{" "}
            <Meters rows={c?.meters} fmt={fmt} />
          </>
        );
      default:
        // Do not expose editors before the initial interface snapshot arrives.
        if (page === 5 && (!net || !c)) {
          return (
            <div role="status" className="panel">
              {net === null || c === null
                ? "网络状态读取失败，正在重试…"
                : "读取网络状态…"}
            </div>
          );
        }
        return (
          <Controls
            key={page + "-" + (c?.revision ?? "waiting")}
            data={page === 9 ? { ...data, hostname: samples.at(-1)?.host } : data}
            run={run}
            read={api}
            reviewing={!!pending}
            review={false}
            dns={dns}
            probing={probing}
            checkDNS={() => checkDNS(true)}
            canTest={admin && !busy && !pending}
            admin={admin}
            page={page}
          />
        );
    }
  }
  return (
    <div className={compactNav ? "shell compact-nav" : "shell"}>
      {menu && (
        <button
          aria-label="关闭菜单"
          className="shade"
          onClick={() => toggle(false)}
        />
      )}
      <aside id="sidebar" className={menu ? "open" : ""}>
        <Brand compact />
        <nav aria-label="主导航">
          {sections.map((item, index) => {
            const Icon = item.icon;
            return (
              <Fragment key={item.title}>
                {sections[index - 1]?.group !== item.group && (
                  <small>{item.group}</small>
                )}
                <button
                  title={item.title}
                  aria-label={item.title}
                  aria-current={section === item ? "page" : undefined}
                  onClick={() => go(item.children[0])}
                >
                  <Icon size={18} />
                  <span>{item.title}</span>
                </button>
              </Fragment>
            );
          })}
        </nav>
        <ThemeSwitch {...appearance} />
        <div className="account" title={user.User}>
          <b aria-hidden="true">
            {Array.from(String(user.User))[0]?.toUpperCase()}
          </b>
          <div>
            {user.User}
            <small>{admin ? "管理员" : "只读账户"}</small>
          </div>
        </div>
      </aside>
      <main data-scene={scene}>
        <header>
          <button
            className="mobile"
            aria-label="展开菜单"
            onClick={() => toggle(true)}
          >
            <Menu size={20} />
          </button>
          <button
            className="nav-toggle"
            aria-controls="sidebar"
            aria-expanded={!compactNav}
            aria-label={compactNav ? "展开侧栏" : "收起侧栏"}
            onClick={() => setCompactNav(!compactNav)}
          >
            <PanelLeft />
          </button>
          <span className="bar-divider" />
          <div className="breadcrumb">
            {samples.at(-1)?.host && (
              <><span>{samples.at(-1)?.host}</span><ChevronRight aria-hidden="true" /></>
            )}
            <strong>{section.title}</strong>
          </div>
          <div className="host-status" role="status">
            {fault ? (
              <Badge tone="danger">连接中断</Badge>
            ) : c === null ? (
              <Badge tone="danger">Agent 不可用</Badge>
            ) : !samples.length || !c ? (
              <Badge tone="neutral">正在连接</Badge>
            ) : c.status === "rollback_failed" ? (
              <Badge>撤销失败</Badge>
            ) : c.runtime?.dnsFailed ? (
              <Badge>DNS 异常</Badge>
            ) : c.runtime?.degraded || c.link?.degraded ? (
              <Badge>网关已降级</Badge>
            ) : dnsWarning ? (
              <Badge tone="warning">
                {dns?.error ? "DNS 检测失败" : "系统 DNS 异常"}
              </Badge>
            ) : (
              <Badge>网关运行正常</Badge>
            )}
          </div>
          <span className="bar-divider" />
          <button
            className="theme-toggle"
            aria-label="切换主题"
            title={appearance.dark ? "切换到浅色" : "切换到深色"}
            onClick={() => appearance.choose(!appearance.dark)}
          >
            {appearance.dark ? <Sun size={18} /> : <Moon size={18} />}
          </button>
          <button
            data-action="refresh"
            aria-label="刷新"
            title="刷新"
            onClick={() => reload((t) => t + 1)}
          >
            <RefreshCw size={16} />
          </button>
          <button
            aria-label="退出登录"
            title="退出登录"
            onClick={() => run("auth/logout")}
          >
            <LogOut size={16} />
          </button>
        </header>
        <article>
          <div className="page-heading" data-scene={scene}>
            <div className="page-title">
              <h1>{section.title}</h1>
              <PageHelp key={page} page={page} title={pages[page].title} />
            </div>
            {section.children.length > 1 && (
              <div
                className="section-tabs"
                role="navigation"
                aria-label={section.title + "页面"}
              >
                {section.children.map((i) => (
                  <a
                    key={i}
                    href={pages[i].href}
                    aria-current={page === i ? "page" : undefined}
                  >
                    {pages[i].title}
                  </a>
                ))}
              </div>
            )}
            {page === 1 && admin && profile && (
              <MeshImport
                key={profile?.Revision}
                target={connection}
                disabled={busy || !!pending}
                onPolicy={onImport}
                authorized={mesh?.AuthorizedServer}
                pinned={mesh?.ControlPinned}
                running={mesh?.BackendState === "Running"}
                connect={mesh?.Managed ? (result) => void connectMesh(true, result) : undefined}
              />
            )}
            {page === 0 && (
              <div className="chart-range">
                <Clock3 aria-hidden="true" />
                <select
                  aria-label="流量时间范围"
                  value={secondsShown}
                  onChange={(e) => setSecondsShown(Number(e.target.value))}
                >
                  {[30, 60, 120].map((n) => (
                    <option key={n} value={n}>
                      最近 {n} 秒
                    </option>
                  ))}
                </select>
                <ChevronDown aria-hidden="true" />
              </div>
            )}
          </div>
          {fault && <p className="alert">{fault}</p>}
          {c === null && (
            <p className="alert">
              Agent 不可用，网络操作已停用。请检查本机服务与套接字权限。
            </p>
          )}
          {!admin && <p className="alert">当前为只读账户</p>}
          {saved && !busy && !pending && (
            <div className="toast" role="status">
              已保存
            </div>
          )}
          {busy && !pending && (
            <div className="toast" role="status">
              正在处理，请稍候…
            </div>
          )}
          {!busy && !pending && (notice || result) && (
            <OperationDialog
              title={
                notice ? (failed ? "操作失败" : "操作完成") : result!.title
              }
              wide={result?.wide}
              failed={failed}
              close={() => {
                say("");
                show(null);
              }}
            >
              {notice || result?.body}
            </OperationDialog>
          )}
          {c?.reason && !pending && (
            <p className="alert">上次变更已撤销　{c.reason}</p>
          )}
          {pending && (
            <ChangeReview
              key={c.id + "-" + c.status}
              c={c}
              admin={admin}
              busy={busy}
              failed={failed}
              notice={notice}
              tx={tx}
            />
          )}
          <fieldset
            key={page}
            className="workspace"
            data-page={pages[page].title}
            disabled={!admin || busy || !!pending}
          >
            {pageBody()}
          </fieldset>
        </article>
        <footer className="legal">
          <Copyright full />
        </footer>
      </main>
    </div>
  );
}
function LAN({ p, required = false }: { p: Data; required?: boolean }) {
  return (
    <>
      {[
        ["Interface", "LAN 接口"],
        ["LAN", "网关 LAN 地址"],
        ["CIDR", "本地 CIDR"],
        ["Devices", "授权设备 IPv4，逗号分隔"],
      ].map(([k, v]) => (
        <Field
          key={k}
          name={k}
          label={v}
          required={required}
          defaultValue={p[k] || ""}
        />
      ))}
    </>
  );
}
function App() {
  const [site, update] = useState<Site>(),
    [defaults, base] = useState<Site>();
  const [init, set] = useState<boolean>(),
    [user, login] = useState<Data>(),
    [err, fail] = useState(false);
  function done(u: Data) {
    csrf = u.CSRF;
    login(u);
  }
  useEffect(() => {
    api("setup/status")
      .then(async (v) => {
        update(v.site);
        base(v.defaults);
        if (v.initialized)
          try {
            return done(await api("auth/me"));
          } catch {}
        set(v.initialized);
      })
      .catch(() => fail(true));
  }, []);
  if (!site || !defaults || (!user && init === undefined))
    return (
      <div className="loading">
        {err ? (
          <B onClick={() => location.reload()}>连接失败，重新连接</B>
        ) : (
          "正在连接站点…"
        )}
      </div>
    );
  return (
    <SiteProvider state={{ site, defaults, update }}>
      {user ? (
        <Console user={user} />
      ) : (
        <Entrance
          initialized={!!init}
          authenticate={async (data,setup) => {
            const session = await api(
              setup ? "setup/initialize" : "auth/login",
              data,
            );
            if(session.mustChange) return true;
            done({ ...session, first: setup });
            return false;
          }}
        >
          <Brand />
        </Entrance>
      )}
    </SiteProvider>
  );
}
let preferredTheme: "dark" | "light" | undefined;
try {
  const saved = localStorage.getItem("gw560-theme");
  if (saved === "dark" || saved === "light") preferredTheme = saved;
} catch {
  /* Storage can be disabled. */
}
document.documentElement.dataset.theme = preferredTheme ?? "dark";
createRoot(document.getElementById("root")!).render(<App />);
