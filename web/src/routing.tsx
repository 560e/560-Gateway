import { countSites } from "./site-list";
import { Badge } from "./status";
import { pages } from "./navigation";
import { EditToggle } from "./page-tools";
import { Fact } from "./cards";
import { useEffect, useRef, useState } from "react";
import { Button as B } from "./button";
type Data = Record<string, any>;
type Entry = { IP: string; Mode: string; Node: string };
type Meter = { IP: string; Source: string; Upload: number; Download: number };
export function Routing({
  proxy,
  plan,
  review,
  busy,
  groups,
  events,
  addresses,
}: {
  proxy: Data;
  plan: (s: Data) => void;
  review: boolean;
  busy: boolean;
  groups: Data;
  events?: Data[];
  addresses: string[];
}) {
  const [editing, edit] = useState(false);
  const p = proxy.settings,
    r = p.Routing || {};
  const names: string[] = (proxy.items || [])
    .filter((n: Data) => n.Type === "vless" && n.UDP)
    .map((n: Data) => n.Name);
  const [strategy, choose] = useState(r.Strategy || "fixed");
  const [devices, set] = useState<Entry[]>(r.Assignments || []);
  const [primary, setPrimary] = useState(r.Primary || "");
  const [allowQUIC, setAllowQUIC] = useState(!!r.AllowProxyQUIC);
  const dirty =
    allowQUIC !== !!r.AllowProxyQUIC ||
    strategy !== (r.Strategy || "fixed") ||
    primary !== (r.Primary || "") ||
    JSON.stringify(devices) !== JSON.stringify(r.Assignments || []);
  const allowed = p.Enabled && p.Mode === "rule" && names.length > 0;
  const options = names.map((n) => <option key={n}>{n}</option>);
  function update(i: number, change: Partial<Entry>) {
    set(devices.map((d, j) => (i === j ? { ...d, ...change } : d)));
  }
  return (
    <section className="panel">
      <h2>
        站点与设备分流
        <EditToggle label="分流设置" open={editing} set={edit} />
      </h2>
      {!allowed && (
        <p className="alert">
          请先导入支持 UDP 的 VLESS 节点，并启用规则模式。
        </p>
      )}
      {!editing && (
        <ul className="service-facts">
          <Fact title="代理站点">
            <a
              className="site-count"
              href={pages[10].href}
              aria-label="编辑代理站点"
            >
              {" "}
              {countSites(r.ProxySites)} 条 ›
            </a>
          </Fact>
          <Fact title="直连站点">
            <a
              className="site-count"
              href={pages[11].href}
              aria-label="编辑直连站点"
            >
              {" "}
              {countSites(r.DirectSites)} 条 ›
            </a>
          </Fact>
          <Fact title="设备分流">{r.Assignments?.length || 0} 台</Fact>
          <Fact title="QUIC 兼容模式">{!allowed ? "未启用分流" : r.AllowProxyQUIC ? "关闭" : "开启"}</Fact>
          <Fact title="选路方式">
            {r.Strategy === "url-test"
              ? "延迟优选"
              : r.Strategy === "fallback"
                ? "故障转移"
                : "固定节点"}
          </Fact>
          {groups["GW560-Auto"]?.Now && (
            <Fact title="当前节点">{groups["GW560-Auto"].Now}</Fact>
          )}
        </ul>
      )}
      <div hidden={!editing}>
        <form
          id="routing-plan"
          onSubmit={(e) => {
            e.preventDefault();
            if (!dirty || busy || !allowed) return;
            plan({
              Kind: "proxy",
              Edit: "routing",
              Routing: {
                ...r,
                AllowProxyQUIC: allowQUIC,
                Strategy: strategy,
                Primary: primary,
                Assignments: devices,
              },
            });
          }}
        >
          <div className="fields">
            <label>
              选路方式
              <select value={strategy} onChange={(e) => choose(e.target.value)}>
                <option value="fixed">固定节点</option>
                <option value="fallback" disabled={names.length < 2}>
                  故障转移
                </option>
                <option value="url-test" disabled={names.length < 2}>
                  延迟优选
                </option>
              </select>
            </label>
            <label>
              {strategy === "fixed" ? "默认节点" : "优先节点"}
              <select
                name="primary"
                value={primary}
                onChange={(e) => setPrimary(e.target.value)}
              >
                <option value="">沿用入口默认值</option>
                {options}
              </select>
            </label>
          </div>
          {names.length < 2 && <small>自动切换需至少两个 UDP 节点</small>}
          <label>
            QUIC 兼容模式
            <input type="checkbox" checked={!allowQUIC} onChange={(e) => setAllowQUIC(!e.target.checked)} />
          </label>
          <p className="hint">拒绝需要代理的 UDP 443 流量，让浏览器回退到 TCP。直连流量不受影响。仅支持 UDP 443 的应用需关闭此项。</p>
          <details open={devices.length > 0}>
            <summary>设备分流 · {devices.length} 台</summary>
            <p>仅适用于透明代理设备，设备直连优先</p>
            <datalist id="route-ips">
              {Array.from(new Set(addresses)).map((ip) => (
                <option value={ip} key={ip} />
              ))}
            </datalist>
            {devices.map((d, i) => (
              <div key={i} className="fields fields-4 device-route">
                <label>
                  设备 IPv4
                  <input
                    required
                    list="route-ips"
                    value={d.IP}
                    onChange={(e) => update(i, { IP: e.target.value.trim() })}
                  />
                </label>
                <label>
                  分流策略
                  <select
                    value={d.Mode}
                    onChange={(e) =>
                      update(i, {
                        Mode: e.target.value,
                        Node: e.target.value === "direct" ? "" : d.Node,
                      })
                    }
                  >
                    <option value="smart">智能分流</option>
                    <option value="global">全局代理</option>
                    <option value="direct">仅直连</option>
                  </select>
                </label>
                <label>
                  指定节点
                  <select
                    disabled={d.Mode === "direct"}
                    value={d.Node}
                    onChange={(e) => update(i, { Node: e.target.value })}
                  >
                    <option value="">跟随默认</option>
                    {options}
                  </select>
                </label>
                <B
                  type="button"
                  variant="outline"
                  onClick={() => set(devices.filter((_, j) => i !== j))}
                >
                  移除
                </B>
              </div>
            ))}
            <B
              type="button"
              variant="outline"
              onClick={() =>
                set([...devices, { IP: "", Mode: "smart", Node: "" }])
              }
            >
              添加设备策略
            </B>
          </details>
        </form>
      </div>
      <details>
        <summary>节点检测与切换记录</summary>
        {names.map((n) => {
          const h = groups[n]?.History || [];
          return (
            <div key={n} className="line">
              <span>{n}</span>
              <strong className="status-row">
                {h.length ? (
                  h.slice(-5).map((a: Data, i: number) => (
                    <Badge key={i} tone={a.Delay > 0 ? "ok" : "danger"}>
                      {a.Delay > 0 ? a.Delay + " ms" : "失败"}
                    </Badge>
                  ))
                ) : (
                  <Badge tone="neutral">暂无检测</Badge>
                )}
              </strong>
            </div>
          );
        })}
        {(events || []).map((e, i) => (
          <div className="line" key={i}>
            <span>{new Date(e.At * 1000).toLocaleString()}</span>
            <strong>{e.Node}</strong>
          </div>
        ))}
      </details>
      {editing && (
        <div className="edit-actions">
          <B
            type="button"
            variant="outline"
            onClick={() => {
              choose(r.Strategy || "fixed");
              set(r.Assignments || []);
              setPrimary(r.Primary || "");
              setAllowQUIC(!!r.AllowProxyQUIC);
              edit(false);
            }}
          >
            取消
          </B>
          <B form="routing-plan" disabled={busy || !allowed || !dirty}>
            {review ? "预览分流设置" : "保存分流设置"}
          </B>
        </div>
      )}
    </section>
  );
}
export function Meters({
  rows,
  fmt,
}: {
  rows?: Meter[];
  fmt: (n: number) => string;
}) {
  const prev = useRef<{ time: number; bytes: Map<string, number> } | null>(
    null,
  );
  const [speeds, set] = useState<Record<string, number>>({});
  useEffect(() => {
    if (!rows) return;
    const time = performance.now(),
      bytes = new Map<string, number>(),
      rates: Record<string, number> = {};
    for (const m of rows) {
      const n = m.Upload + m.Download;
      bytes.set(m.IP, n);
      const before = prev.current?.bytes.get(m.IP);
      if (
        prev.current &&
        before != null &&
        n >= before &&
        time - prev.current.time > 500
      )
        rates[m.IP] = Math.round(
          ((n - before) * 1000) / (time - prev.current.time),
        );
    }
    prev.current = { time, bytes };
    set(rates);
  }, [rows]);
  return (
    <section className="panel">
      <h2>设备流量排行</h2>
      {rows?.length ? (
        <>
          <div className="meter-scroll">
            <table>
              <thead>
                <tr>
                  {["设备 IP", "入口", "上传", "下载", "总计", "当前速率"].map(
                    (x) => (
                      <th key={x}>{x}</th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.map((m) => (
                  <tr key={m.IP}>
                    <td>{m.IP}</td>
                    <td>{m.Source}</td>
                    <td>{fmt(m.Upload)}</td>
                    <td>{fmt(m.Download)}</td>
                    <td>{fmt(m.Upload + m.Download)}</td>
                    <td>
                      {speeds[m.IP] != null ? fmt(speeds[m.IP]) + "/s" : "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <p>暂无公网流量</p>
      )}
    </section>
  );
}
