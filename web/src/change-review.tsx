import { useEffect, useRef, useState } from "react";
import { ShieldCheck } from "lucide-react";
import { Button as B } from "./button";

type Data = Record<string, any>;
const names: Record<string, string> = {
  Enabled: "启用状态",
  Gateway: "接管范围",
  LAN: "本机地址",
  CIDR: "网段",
  Interface: "网卡",
  Router: "上级路由地址",
  NAT: "同接口回程 NAT",
  IPv4: "IPv4 范围确认",
  Transparent: "透明代理",
  Failure: "故障策略",
  Clients: "设备策略",
  Devices: "适用设备",
  DNS: "DNS 服务",
  WorkMode: "工作模式",
  IPv6: "IPv6 接管",
  AutoIPv6: "IPv6 自动接管",
  SmartDNS: "智能分流",
  ViaProxy: "内核 DNS",
  Upstream: "公网 DNS 上游",
  DNSFallback: "备用 DNS",
  Cache: "缓存条数",
  Domain: "内部域名",
  Resolver: "内部解析地址",
  TailDomain: "尾网域名",
  TailResolver: "尾网解析地址",
  ReverseCIDR: "内部反向解析网段",
  TestDomain: "探测域名",
  InternalTest: "内部探测域名",
  Port: "HTTP / SOCKS 端口",
  ControllerPort: "控制器端口",
  TProxyPort: "透明代理端口",
  DNSPort: "内核 DNS 端口",
  ProxyDNS: "内核 DNS 上游",
  Mode: "分流方式",
  ViaNode: "代理节点",
  Routes: "通告子网",
  Exit: "出口节点",
  AcceptRoutes: "接收远程路由",
  AcceptDNS: "尾网 DNS",
  Accelerated: "智能加速",
  Concurrent: "TCP 并发连接",
  CacheDNS: "DNS 缓存",
  KeepAlive: "连接保活",
  FastOpen: "TCP 快速打开",
  Multiplex: "多路复用",
  Strategy: "选路方式",
  Primary: "首选节点",
  ProxySites: "代理站点列表",
  DirectSites: "直连站点列表",
  Assignments: "设备分流",
  items: "节点配置",
  rules: "分流规则",
  groups: "代理分组",
};
const modes: Record<string, string> = {
  auto: "自动", light: "轻量", standard: "标准",
  direct: "直连",
  smart: "智能分流",
  global: "全局代理",
  rule: "按规则分流",
  block: "阻断受管连接",
  off: "不接管",
  deny: "禁止转发",
  proxy: "规则代理",
  mesh: "仅组网",
  fixed: "固定节点",
  fallback: "故障转移",
  "url-test": "延迟优选",
};
const titles: Record<string, string> = {
  performance: "性能模式",
  address: "固定 IP",
  network: "网络",
  mesh: "组网",
  meshproxy: "出口联动",
  proxy: "代理",
};
function fields(v?: Data) {
  const s = v?.settings || {};
  return {
    ...s,
    ...s.Routing,
    WorkMode: s.Kind === "network" ? s.WorkMode || "tproxy" : undefined,
    Accelerated: s.Acceleration?.Enabled,
    Concurrent: s.Acceleration?.Concurrent,
    CacheDNS: s.Acceleration?.CacheDNS,
    KeepAlive: s.Acceleration?.KeepAlive,
    FastOpen: s.Acceleration?.FastOpen,
    Multiplex: s.Acceleration?.Multiplex,
    items: v?.items,
    groups: v?.groups,
    rules: v?.rules,
  } as Data;
}
function label(key: string, v: any): string {
  if (key === "WorkMode")
    return v === "tun" ? "TUN" : v === "explicit" ? "普通代理" : "TProxy";
  if (v == null || v === "" || (Array.isArray(v) && !v.length)) return "未设置";
  if (typeof v === "boolean")
    return key === "Gateway"
      ? v
        ? "整个 LAN 网段"
        : "设备列表"
      : v
        ? "开启"
        : "关闭";
  if (Array.isArray(v))
    return v
      .map((x) =>
        typeof x === "string"
          ? x
          : key === "Assignments"
            ? [x.IP, modes[x.Mode], x.Node].filter(Boolean).join(" · ")
            : key === "Clients"
              ? [
                  x.IP,
                  x.Name,
                  x.MAC,
                  modes[x.Policy],
                  modes[x.Failure],
                  x.DNS ? "允许 DNS" : "",
                ]
                  .filter(Boolean)
                  .join(" · ")
              : key === "groups"
                ? [x.Name, x.Type, ...(x.Proxies || [])].join(" · ")
                : [
                    x.Name,
                    x.Type,
                    x.Network,
                    x.Port,
                    x.TLS ? "TLS" : "",
                    x.UDP ? "UDP" : "",
                  ]
                    .filter(Boolean)
                    .join(" · "),
      )
      .join("\n");
  return (
    (["Mode", "Strategy", "Failure"].includes(key) ? modes[v] : null) ??
    String(v)
  );
}

export function ChangeReview({
  c,
  admin,
  busy,
  failed,
  notice,
  tx,
}: {
  c: Data;
  admin: boolean;
  busy: boolean;
  failed: boolean;
  notice: string;
  tx: (op: string) => void;
}) {
  const review = useRef<HTMLElement>(null);
  useEffect(() => {
    review.current?.scrollIntoView({ block: "nearest" });
  }, []);
  const [now, setTime] = useState(Date.now());
  const ready = c.status === "validated",
    waiting = c.status === "awaiting_confirm";
  useEffect(() => {
    if (!waiting) return;
    const id = setInterval(() => setTime(Date.now()), 1000);
    return () => clearInterval(id);
  }, [waiting]);
  const remaining = Math.max(0, Math.ceil(c.deadline - now / 1000));
  const a = fields(c.before),
    b = fields(c.after);
  const title = ready
    ? (titles[b.Kind] || "配置") + "变更预览"
    : waiting
      ? "等待确认 · " + remaining + " 秒"
      : (
          {
            applying: "正在应用变更",
            rolling_back: "正在撤销",
            rollback_failed: "撤销失败",
          } as Data
        )[c.status] || "变更状态";
  const changes = Object.keys(names).filter(
    (key) => label(key, a[key]) !== label(key, b[key]),
  );
  const moving = b.Kind==="address" && b.LAN!==a.LAN;
  const reconnect = moving && location.protocol==="https:" && location.hostname===a.LAN;
  const unchanged = ready && b.Kind === "mesh" && changes.length === 0;
  const message = unchanged
    ? "配置未变，请撤销此次预览。"
    : waiting
      ? "超时将自动撤销。" + (c.requireSSH ? "请新建并保持 SSH 会话。" : "")
      : ready
        ? "应用后 " + (c.timeout || 120) + " 秒内未确认将自动撤销。"
        : "";
  return (
    <section ref={review} className="panel change-review" aria-label={title}>
      <div className="review-line">
        <ShieldCheck size={17} />
        <strong>{title}</strong>
        <span>{message}</span>
        <div className="actions">
          <B
            disabled={
              !admin ||
              busy ||
              !["validated", "awaiting_confirm", "rollback_failed"].includes(
                c.status,
              )
            }
            variant="outline"
            onClick={() => tx("rollback")}
          >
            撤销
          </B>
          {ready && !unchanged && (
            <B disabled={!admin || busy} onClick={() => tx("apply")}>
              应用并进行健康检查
            </B>
          )}
          {waiting && reconnect && <a href={"https://"+b.LAN+(location.port?":"+location.port:"")+"/"} target="_blank" rel="noreferrer">登录新地址 {b.LAN} 确认 ↗</a>}
          {waiting && !reconnect && (
            <B
              disabled={!admin || busy || !remaining}
              onClick={() => tx("confirm")}
            >
              确认连接正常
            </B>
          )}
        </div>
      </div>
      {b.Kind==="performance" && <p className="hint">{modes[a.Mode]} → {modes[b.Mode]}，代理和 DNS 可能短暂重连。</p>}
      {b.Kind==="address" && <p className="hint">{moving ? "变更为 "+b.LAN+"。确认后永久保存，旧 IP 保留至重启。请同步修改终端网关和 DNS。"+(reconnect?"新地址可能需要重新信任证书。":"") : "将当前 DHCP 地址 "+b.LAN+" 固定，重启后不再自动获取。"}</p>}
      {c.reason && (
        <p role="alert" className="alert">
          {c.reason}
        </p>
      )}
      {notice && (
        <p
          role={failed ? "alert" : "status"}
          className={failed ? "error" : "hint"}
        >
          {notice}
        </p>
      )}
      <details>
        <summary>
          查看变更{changes.length > 0 ? " · " + changes.length + " 项" : ""}
        </summary>
        {changes.length ? (
          <section className="diff">
            <h3>配置差异</h3>
            <table>
              <thead>
                <tr>
                  <th>字段</th>
                  <th>变更前</th>
                  <th>拟应用</th>
                </tr>
              </thead>
              <tbody>
                {changes.map((k) => (
                  <tr key={k}>
                    <td>
                      {k === "Mode" && b.Kind==="performance" ? "性能模式" : k === "DNS" && b.Kind === "meshproxy"
                        ? "公网 DNS 联动"
                        : names[k]}
                    </td>
                    <td>{label(k, a[k])}</td>
                    <td>{label(k, b[k])}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        ) : (
          <p>可显示的字段没有变化，请核对完整配置。</p>
        )}
        {b.Kind === "mesh" && c.disableLink && (
          <p>关闭出口节点将同时关闭出口代理联动。</p>
        )}
        {b.Kind === "meshproxy" && (
          <p>
            仅作用于已获授权并选择本机为出口的设备。
            {b.Failure === "direct"
              ? "代理故障时，新连接将使用网关公网地址。"
              : ""}
          </p>
        )}
        {b.Kind === "mesh" && b.Routes?.length > 0 && (
          <p>
            接收新路由后，管理电脑可能改用组网 IP 访问后台。请先核对 HTTPS
            允许来源。
          </p>
        )}
        <details>
          <summary>查看完整配置（已隐藏凭据）</summary>
          <div className="columns">
            {[c.before, c.after].map((v, i) => (
              <div key={i}>
                <strong>{i ? "拟应用" : "当前配置"}</strong>
                <pre>{JSON.stringify(v, null, 2)}</pre>
              </div>
            ))}
          </div>
        </details>
        {c.rules && (
          <details>
            <summary>查看本次防火墙规则和策略路由资源</summary>
            <pre>
              {JSON.stringify(c.resources)}
              {"\n"}
              {c.rules}
            </pre>
          </details>
        )}
      </details>
    </section>
  );
}
