import { EditToggle } from "./page-tools";
import { ArrowLeftRight, Link2 } from "lucide-react";
import { Panel } from "./panel";
import { Badge, SwitchRow } from "./status";
import type { ReactNode } from "react";
import { useState } from "react";
import { Fact } from "./cards";
import { Button as B } from "./button";

type Data = Record<string, any>;
export function MeshExit({
  link,
  proxy,
  mesh,
  busy,
  plan,
  fmt,
  history,
}: {
  history: ReactNode;
  link: Data;
  proxy: Data;
  mesh: Data;
  busy: boolean;
  plan: (s: Data) => void;
  fmt: (n: number) => string;
}) {
  const [editing, edit] = useState(false);
  const cfg = link.settings || {};
  const [enabled, toggle] = useState(!!cfg.Enabled);
  const [devices, pick] = useState<string[]>(cfg.Devices || []);
  const [mode, choose] = useState(cfg.Mode || "smart");
  const [failure, onFail] = useState(cfg.Failure || "direct");
  const [dns, setDNS] = useState(cfg.DNS ?? true);
  const nodes = (proxy?.items || []).filter(
    (n: Data) => n.Type === "vless" && n.UDP,
  );
  const [selected, setNode] = useState(cfg.ViaNode || "");
  const node = selected || nodes[0]?.Name || "";
  const peers = (mesh?.Peers || [])
    .filter((p: Data) => !p.Expired)
    .map((p: Data) => ({
      name: p.HostName,
      online: p.Online,
      ip: p.TailscaleIPs?.find(
        (s: string) => s.includes(".") && !s.includes(":"),
      ),
    }))
    .filter((p: Data) => p.ip);
  const warning = !mesh?.Settings?.Exit
    ? "请先在上方发布出口节点，并在控制面批准出口。"
    : !proxy?.settings?.Enabled || proxy.settings.Mode !== "rule"
      ? "请在代理总览启用「按规则分流」。"
      : !nodes.length
        ? "请先导入并启用支持 UDP 的 VLESS 节点。"
        : "";
  const changed =
    enabled !== !!cfg.Enabled ||
    (enabled &&
      (node !== cfg.ViaNode ||
        mode !== cfg.Mode ||
        failure !== cfg.Failure ||
        dns !== cfg.DNS ||
        [...devices].sort().join() !== [...(cfg.Devices || [])].sort().join()));
  const valid =
    devices.length > 0 &&
    devices.every((ip) => peers.some((p: Data) => p.ip === ip)) &&
    nodes.some((n: Data) => n.Name === node);
  const status = !cfg.Enabled
    ? "已关闭"
    : !link.active
      ? "等待恢复"
      : link.degraded
        ? cfg.Failure === "direct"
          ? "故障回退中"
          : "代理流量已阻断"
        : cfg.Mode === "smart"
          ? "智能分流中"
          : "全局代理中";
  return (
    <div className="pair mesh-exit">
      <Panel
        title="出口联动"
        icon={Link2}
        art={!editing && !cfg.Enabled ? "uplink" : undefined}
        action={<EditToggle label="出口联动" open={editing} set={edit} />}
      >
        {!editing && (
          <ul className="service-facts">
            <Fact title="当前状态">
              <Badge>{status}</Badge>
            </Fact>
            {cfg.Enabled && (
              <>
                <Fact title="VLESS 节点">{cfg.ViaNode || "—"}</Fact>
                <Fact title="适用设备">{cfg.Devices?.length || 0} 台</Fact>
                <Fact title="代理故障时">
                  {cfg.Failure === "block" ? "阻断代理流量" : "回退直连"}
                </Fact>
              </>
            )}
          </ul>
        )}
        {!editing && !cfg.Enabled && (
          <p className="exit-hint">启用后，可为使用本机出口的授权设备设置公网代理。</p>
        )}
        {warning && (editing ? enabled : cfg.Enabled) && (
          <p className="alert">{warning}</p>
        )}
        <div hidden={!editing}>
          <form
            id="mesh-link"
            onSubmit={(e) => {
              e.preventDefault();
              if (!changed) return;
              plan(
                enabled
                  ? {
                      Kind: "meshproxy",
                      Enabled: true,
                      ViaNode: node,
                      Mode: mode,
                      Devices: devices,
                      Failure: failure,
                      DNS: dns,
                    }
                  : { Kind: "meshproxy", Enabled: false },
              );
            }}
          >
            <SwitchRow
              label="启用出口代理联动"
              checked={enabled}
              onChange={(e) => toggle(e.target.checked)}
            />
            {enabled && (
              <>
                <div className="fields">
                  <label>
                    分流方式
                    <select
                      value={mode}
                      onChange={(e) => choose(e.target.value)}
                    >
                      <option value="smart">智能分流</option>
                      <option value="global">全局代理</option>
                    </select>
                  </label>
                  <label>
                    VLESS 节点
                    <select
                      required
                      value={node}
                      onChange={(e) => setNode(e.target.value)}
                    >
                      {nodes.map((n: Data) => (
                        <option key={n.Name} value={n.Name}>
                          {n.Name}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label>
                    故障处理
                    <select
                      value={failure}
                      onChange={(e) => onFail(e.target.value)}
                    >
                      <option value="direct">自动回退直连</option>
                      <option value="block">阻断代理流量</option>
                    </select>
                  </label>
                  <SwitchRow
                    label="联动公网 DNS"
                    checked={dns}
                    onChange={(e) => setDNS(e.target.checked)}
                  />
                </div>
                <details open={devices.length === 0}>
                  <summary>适用设备 · {devices.length} 台</summary>
                  <div className="mesh-exit-peers">
                    {peers.map((p: Data) => (
                      <label key={p.ip}>
                        <input
                          type="checkbox"
                          checked={devices.includes(p.ip)}
                          onChange={(e) =>
                            pick(
                              e.target.checked
                                ? [...devices, p.ip]
                                : devices.filter((ip) => ip !== p.ip),
                            )
                          }
                        />
                        <span>
                          {p.name}{" "}
                          <small>
                            {p.ip} <Badge>{p.online ? "在线" : "离线"}</Badge>
                          </small>
                        </span>
                      </label>
                    ))}
                    {devices
                      .filter((ip) => !peers.some((p: Data) => p.ip === ip))
                      .map((ip) => (
                        <label key={ip}>
                          <input
                            type="checkbox"
                            checked
                            onChange={() =>
                              pick(devices.filter((x) => x !== ip))
                            }
                          />
                          {ip} <Badge tone="danger">已失效</Badge> 请取消选择
                        </label>
                      ))}
                  </div>
                  <p>仅对已获授权并使用本机出口的设备生效</p>
                </details>
                {failure === "direct" && (
                  <p>代理故障时，新连接会使用网关公网 IP。</p>
                )}
              </>
            )}
            {editing && (
              <div className="edit-actions">
                <B
                  type="button"
                  variant="outline"
                  onClick={() => {
                    toggle(!!cfg.Enabled);
                    pick(cfg.Devices || []);
                    choose(cfg.Mode || "smart");
                    onFail(cfg.Failure || "direct");
                    setDNS(cfg.DNS ?? true);
                    setNode(cfg.ViaNode || "");
                    edit(false);
                  }}
                >
                  取消
                </B>
                <B
                  form="mesh-link"
                  disabled={
                    busy ||
                    !changed ||
                    (enabled ? !!warning || !valid : !cfg.Enabled)
                  }
                >
                  保存并生效
                </B>
              </div>
            )}
          </form>
        </div>
      </Panel>
      <Panel title="出口流量" icon={ArrowLeftRight}>
        <ul className="service-facts">
          {" "}
          <Fact title="公网直连">{fmt(link.direct || 0)}</Fact>
          <Fact title={link.classify ? "送入分流" : "VLESS 代理"}>
            {fmt(link.proxy || 0)}
          </Fact>
          <Fact title="DNS 联动">{fmt(link.dns || 0)}</Fact>
        </ul>
        {history}
        {link.degraded && (
          <p className="alert">
            代理健康检查未通过。恢复后将自动切回。已阻断{" "}
            {fmt(link.blocked || 0)}。
          </p>
        )}
      </Panel>
    </div>
  );
}
