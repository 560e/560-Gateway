import { DataTable } from "./data-table";
import { Panel as Card } from "./panel";
import {
  Cpu,
  Rss,
  Route,
  Gauge,
  EthernetPort,
  UsersRound,
  LockKeyhole,
  DatabaseBackup,
  UserPlus,
  KeyRound,
  Monitor,
  Copy,
  Download,
  Upload,
  SquareTerminal,
  ShieldAlert,
  ChevronRight,
  RefreshCw,
  Server,
  ClipboardList,
  Activity,
  Layers,
  Network as NetworkIcon,
  Globe,
  Router,
  Settings2,
  ShieldCheck,
} from "lucide-react";
import { Editor, EditToggle } from "./page-tools";
import { OperationDialog } from "./operation-result";
import { useNodeLatency } from "./node-latency";
import { Badge, SwitchRow } from "./status";
import { SiteEditor } from "./site";
import { InfoCard } from "./cards";
import {
  Fragment,
  useState,
  useEffect,
  type FormEvent,
  type ReactNode,
} from "react";
import { Button as B } from "./button";
import { Plus, Trash2, Check, Clock3, ArrowUp, ArrowDown } from "lucide-react";
type D = Record<string, any>;
type Call = (
  path: string,
  payload?: D,
  method?: string,
  file?: string,
) => Promise<any>;
type Props = {
  dns?: D;
  probing: boolean;
  checkDNS: () => void;
  data: D;
  run: Call;
  read: (path: string, body?: D) => Promise<any>;
  reviewing: boolean;
  review: boolean;
  canTest: boolean;
  page: number;
  admin: boolean;
};
const list = (s: string) => s?.split(/[,，\s]+/).filter(Boolean) || [];
import { Summary } from "./summary";
function GridTable({
  name,
  headers,
  children,
}: {
  name: string;
  headers: string;
  children: ReactNode;
}) {
  return (
    <div className={"records " + name} tabIndex={0}>
      <DataTable headers={headers}>{children}</DataTable>
    </div>
  );
}
function TrustedDNSStatus({ status }: { status?: D }) {
  const failures = status?.Failures || 0;
  return (
    <>
      <Line title="加密 DNS 探测">
        <Badge tone={!status?.Checked ? "neutral" : failures ? "warning" : "ok"}>
          {!status?.Checked ? "暂无结果" : failures >= 2 ? "连续异常，按故障策略处理" : failures ? "异常，等待复测" : "正常"}
        </Badge>
        {status?.Checked ? " · " + dates(status.Checked) : null}
      </Line>
      {!!status?.Recovered && (
        <Line title="最近恢复">
          {dates(status.Recovered)} · 清缓存后恢复 {status.Repairs} 次
        </Line>
      )}
    </>
  );
}

function Line({ title, children }: { title: ReactNode; children: ReactNode }) {
  return (
    <div className="line">
      <span>{title}</span>
      <strong>{children}</strong>
    </div>
  );
}
const field = (
  label: string,
  name: string,
  v?: any,
  type = "text",
  required = false,
  placeholder = "",
) => (
  <label>
    {label}
    <input
      name={name}
      defaultValue={v}
      type={type}
      required={required}
      placeholder={placeholder}
      autoComplete={type === "password" ? "new-password" : "off"}
    />
  </label>
);
const check = (label: string, name: string, on = false) => (
  <label>
    <input type="checkbox" name={name} defaultChecked={on} />
    {label}
  </label>
);
const submit =
  (f: (v: D, form: HTMLFormElement) => void) =>
  (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    f(Object.fromEntries(new FormData(e.currentTarget)), e.currentTarget);
  };
const dates = (n: number) => (n ? new Date(n * 1000).toLocaleString() : "—");
function CancelDetails() {
  return (
    <B type="button" variant="outline" onClick={e => {
      e.currentTarget.form?.reset();
      e.currentTarget.closest("details")?.removeAttribute("open");
    }}>取消</B>
  );
}
function Subs({ data, run, reviewing }: Props) {
  const [edit, set] = useState<D>({});
  const [editor, open] = useState(false);
  const [source, setSource] = useState("");
  const select = (item: D) => {
    setSource("");
    set(item);
    open(true);
  };
  const links = source.trim()
    ? /^vless:\/\//i.test(source.trim())
    : !!edit.links;
  const batch = source.includes("\n");
  const count = source.split("\n").filter((line) => line.trim()).length;
  const base = "subscriptions";

  const [selected, setSelected] = useState("");
  const sub = data.subs?.find((x: D) => x.id === selected);
  const close = () => {
    open(false);
    setSource("");
    set({});
  };
  return (
    <>
      <Card
        title="订阅列表"
        icon={Rss}
        action={
          <B variant="outline" onClick={() => select({})}>
            <Plus size={15} />
            新增订阅
          </B>
        }
      >
        {data.subs?.length === 0 && <p>暂无订阅</p>}
        <GridTable
          name="subscriptions"
          headers="名称|拉取计划|上次成功|下次计划|连续失败|操作"
        >
          {data.subs?.map((s: D) => (
            <tr key={s.id}>
              <td>
                {s.name}
                {s.plain && <Badge tone="warning">允许明文 HTTP</Badge>}
              </td>
              <td>
                <div className="status-row">
                  {s.links && <Badge tone="accent">本地 VLESS</Badge>}
                  {s.disabled ? (
                    <Badge>已暂停</Badge>
                  ) : s.due ? (
                    <Badge tone="accent">每 {s.hours} 小时</Badge>
                  ) : (
                    <Badge tone="neutral">手动</Badge>
                  )}
                </div>
              </td>
              <td>{dates(s.updated)}</td>
              <td>{s.links ? "—" : dates(s.due)}</td>
              <td>
                {s.links ? (
                  "—"
                ) : s.failures ? (
                  <Badge tone="danger">{s.failures}</Badge>
                ) : (
                  0
                )}
              </td>
              <td>
                <div className="actions">
                  <B data-action="check"
                    variant="outline"
                    disabled={s.disabled}
                    onClick={() => run(base + "/" + s.id + "/test")}
                  >
                    测试订阅
                  </B>
                  <B data-action="refresh"
                    onClick={() => run(base + "/" + s.id + "/refresh")}
                    disabled={s.disabled}
                  >
                    刷新并应用
                  </B>
                  <B data-action="edit" variant="outline" onClick={() => select(s)}>
                    编辑
                  </B>
                  <B variant="outline" onClick={() => setSelected(s.id)}>
                    查看缓存
                  </B>
                  <B
                    variant="destructive"
                    onClick={() =>
                      confirm("删除此订阅和缓存？") &&
                      run(base + "/" + s.id, {}, "DELETE")
                    }
                  >
                    删除
                  </B>
                </div>
              </td>
            </tr>
          ))}
        </GridTable>
      </Card>
      {editor && (
        <Editor title={edit.id ? "修改订阅" : "添加订阅"} close={close}>
          <form
            key={edit.id || "new"}
            onSubmit={submit(async (v, f) => {
              const special = !!v.Scope || !!v.plain;
              if (
                special &&
                !confirm(
                  "确认仅从指定来源下载？内网授权会允许访问所填网段，HTTP 明文可能泄露内容和凭据。",
                )
              )
                return;
              const id = await run(
                  edit.id ? base + "/" + edit.id : base,
                  {
                    Name: v.Name,
                    URL: source.trim(),
                    Scope: v.Scope,
                    PlainHTTP: !!v.plain,
                    Confirm: special ? "authorize-source" : "",
                    Disabled: !!v.disabled,
                    Daily: !!v.daily,
                    Interval: Number(v.hours || 24),
                  },
                  edit.id ? "PUT" : "POST",
                );
              if (id) {
                if (!v.disabled && typeof id === "string" && (!edit.id || source.trim()))
                  await run(base + "/" + encodeURIComponent(id) + "/refresh");
                f.reset();
                close();
              }
            })}
          >
            <div className="subscription-source">
              {field("名称", "Name", edit.name, "text", true)}
              <label>
                订阅地址或 VLESS 链接
                <input
                  name="URL"
                  autoComplete="new-password"
                  type={batch ? "text" : "password"}
                  placeholder={
                    edit.id ? "留空保留原地址或链接" : "https:// 或 vless://"
                  }
                  required={!edit.id}
                  value={batch ? "已粘贴 " + count + " 行，内容已隐藏" : source}
                  readOnly={batch}
                  onChange={(e) => setSource(e.currentTarget.value)}
                  onPaste={(e) => {
                    const text = e.clipboardData
                      .getData("text")
                      .trim()
                      .replace(/\r\n?/g, "\n");
                    if (text.includes("\n") || batch) {
                      e.preventDefault();
                      setSource(text);
                    }
                  }}
                />
              </label>
            </div>
            {batch && (
              <B type="button" variant="outline" onClick={() => setSource("")}>
                清空粘贴内容
              </B>
            )}
            {!links && (
              <details open={!!edit.scope || !!edit.plain}>
                <summary>特殊来源授权</summary>
                {field(
                  "仅允许这个私网网段（/24 至 /32）",
                  "Scope",
                  edit.scope,
                  "text",
                  false,
                  "例如 192.168.1.10/32",
                )}
                {check("允许 HTTP 明文传输（80）", "plain", edit.plain)}
                <p>仅授权此订阅的同一主机</p>
              </details>
            )}
            <div className="schedule">
              {!links && (
                <>
                  {check("定时缓存", "daily", !!edit.due)}
                  {field(
                    "间隔（小时，1–720）",
                    "hours",
                    edit.hours || 24,
                    "number",
                    true,
                  )}
                </>
              )}
              {check("暂停订阅", "disabled", edit.disabled)}
            </div>
            <p>
              {links
                ? "每行一条，默认选择首个节点。应用后替换节点、分组和规则。"
                : "默认仅限公网 HTTPS 443。保存新地址会替换节点、分组和规则。"}
            </p>
            <div className="edit-actions">
                <B type="button" variant="outline" onClick={close}>取消</B>
                <B>{edit.id ? "保存修改" : "添加订阅"}</B>
              </div>
          </form>
        </Editor>
      )}
      {sub && !reviewing && (
        <Editor title={sub.name + " · 缓存版本"} close={() => setSelected("")}>
          <Line title="最近尝试">{dates(sub.attempted)}</Line>
          <Line title="拉取结果">
            {!sub.result ? (
              <Badge tone="neutral">暂无记录</Badge>
            ) : ["更新成功", "测试通过，未修改缓存"].includes(sub.result) ? (
              <Badge tone="ok">{sub.result}</Badge>
            ) : (
              <>
                <Badge tone="danger">失败</Badge> {sub.result}
              </>
            )}
          </Line>
          <Line title="私网范围">
            {sub.scope || <Badge tone="neutral">未授权</Badge>}
          </Line>
          <Line title="明文 HTTP">
            <Badge tone={sub.plain ? "warning" : "neutral"}>
              {sub.plain ? "已允许" : "未允许"}
            </Badge>
          </Line>
          <div className="actions">
            {sub.updated > 0 && (
              <B
                disabled={sub.disabled}
                onClick={() => run(base + "/" + sub.id + "/cached")}
              >
                应用当前缓存
              </B>
            )}
            {sub.previous && (
              <B
                variant="outline"
                disabled={sub.disabled}
                onClick={() => run(base + "/" + sub.id + "/previous")}
              >
                应用上一版本
              </B>
            )}
          </div>
        </Editor>
      )}
    </>
  );
}
function Nodes({ data, run, read, canTest, review, reviewing }: Props) {
  const cfg = data.change?.proxy || {},
    items: D[] = cfg.items || [],
    groups: D = data.groups?.Proxies || {};
  const [editor, open] = useState(false);
  const [addingRule, showRule] = useState(false);
  const close = () => {
    open(false);
    set({});
  };
  const [edit, set] = useState<D>({}),
    [rules, update] = useState<string[]>(cfg.rules || []),
    [chosen, pick] = useState<string[]>([]);
  const [tune, openTune] = useState(false);
  const [downloading, setDownloading] = useState(false);
  const [speed, setSpeed] = useState("");
  const settings = cfg.settings || {};
  const accel = settings.Acceleration || {};
  const pool = items.filter((n) => n.Type === "vless" && n.UDP).length >= 2;
  const enabled = canTest && !!settings.Enabled && !downloading;
  async function download() {
    setDownloading(true);
    try {
      const result = await read("proxy/download", {});
      setSpeed(
        result.Mbps.toFixed(2) + " Mbps · 首字节 " + result.FirstMS + " ms",
      );
    } catch (e) {
      setSpeed(e instanceof Error ? e.message : "测速失败");
    } finally {
      setDownloading(false);
    }
  }
  const { automatic, toggle, samples, testing, measure, order } =
    useNodeLatency(
      items.map((n) => n.Name),
      read,
      enabled,
      !!data.change?.light,
    );
  const selectors = Object.entries(groups).filter(([, v]) => v.Type === "Selector");
  const sorted = [...items].sort(
    (a, b) => (order.get(a.Name) ?? Infinity) - (order.get(b.Name) ?? Infinity),
  );
  const names = Array.from(
    new Set([
      "DIRECT",
      "REJECT",
      ...items.map((x) => x.Name),
      ...(cfg.groups || []).map((x: D) => x.Name),
    ]),
  );
  const change = (obj: D) =>
    run("changes/plan", { Settings: { Kind: "proxy", ...obj } });
  const move = (i: number, to: number) => {
    let copy = [...rules];
    copy.splice(to, 0, ...copy.splice(i, 1));
    update(copy);
  };
  return (
    <>
      {tune && (
        <Editor title="智能加速" close={() => openTune(false)}>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              const f = new FormData(e.currentTarget);
              const result = await change({
                Edit: "acceleration",
                Acceleration: {
                  Enabled: f.has("Enabled"),
                  Concurrent: f.has("Concurrent"),
                  CacheDNS: f.has("CacheDNS"),
                  KeepAlive: f.has("KeepAlive"),
                  FastOpen: f.has("FastOpen"),
                  Multiplex: f.get("Multiplex"),
                },
                Routing: { Strategy: f.get("Strategy") },
              });
              if (result) openTune(false);
            }}
          >
            <SwitchRow
              label="智能加速"
              name="Enabled"
              defaultChecked={accel.Enabled ?? true}
            />
            <div className="fields">
              <SwitchRow
                label="TCP 并发连接"
                name="Concurrent"
                defaultChecked={accel.Concurrent ?? true}
              />
              <SwitchRow
                label="DNS 缓存"
                name="CacheDNS"
                defaultChecked={accel.CacheDNS ?? true}
              />
              <SwitchRow
                label="连接保活"
                name="KeepAlive"
                defaultChecked={accel.KeepAlive ?? true}
              />
              <SwitchRow
                label="TCP 快速打开"
                name="FastOpen"
                defaultChecked={accel.FastOpen ?? false}
              />
              <label>
                多路复用
                <select name="Multiplex" defaultValue={accel.Multiplex || ""}>
                  <option value="">关闭</option>
                  <option>h2mux</option>
                  <option>smux</option>
                  <option>yamux</option>
                </select>
              </label>
              <label>
                节点选路
                <select
                  name="Strategy"
                  defaultValue={settings.Routing?.Strategy || "fixed"}
                >
                  <option value="fixed">固定节点</option>
                  <option value="url-test" disabled={!pool}>
                    延迟优选
                  </option>
                  <option value="fallback" disabled={!pool}>
                    故障转移
                  </option>
                </select>
              </label>
            </div>
            <small>
              仅在 VLESS TCP 服务端支持时开启复用。
              {!pool && "自动选路需至少两个启用 UDP 的 VLESS 节点。"}
            </small>
            <div className="edit-actions">
              <B type="button" variant="outline" onClick={() => openTune(false)}>取消</B>
              <B>保存并生效</B>
            </div>
          </form>
        </Editor>
      )}
      <Card
        title="节点与延迟"
        icon={Gauge}
        action={
          <B
            variant="outline"
            onClick={() => {
              set({});
              open(true);
            }}
          >
            <Plus size={15} />
            添加节点
          </B>
        }
      >
        <div className="actions">
          <B
            variant="outline"
            disabled={!sorted.length}
            onClick={() =>
              pick(chosen.length ? [] : sorted.slice(0, 20).map((x) => x.Name))
            }
          >
            {chosen.length
              ? "取消选择"
              : sorted.length <= 20
                ? "全选"
                : "选择前 20 个"}
          </B>
          <B data-action="check"
            disabled={!enabled || !chosen.length || testing.length > 0}
            onClick={() => measure(chosen, true, true)}
          >
            测速并排序
          </B>
          <B
            variant="outline"
            disabled={chosen.length < 2}
            onClick={() =>
              change({ Edit: "auto", Original: "自动优选", Devices: chosen })
            }
          >
            创建优选组
          </B>
          <SwitchRow
            label={data.change?.light ? "自动测速 · 每 10 秒" : "自动测速 · 每 2 秒"}
            checked={automatic && enabled}
            disabled={!enabled || !items.length}
            onChange={(e) => toggle(e.target.checked)}
          />
          <B
            variant="outline"
            disabled={!enabled}
            onClick={() => openTune(true)}
          >
            智能加速{(accel.Enabled ?? true) ? " · 已开启" : ""}
          </B>
          <B data-action="check"
            variant="outline"
            disabled={!enabled}
            onClick={download}
            title="按当前分流规则下载 2 MB 测试数据"
          >
            {downloading ? "下载中…" : "出口测速"}
          </B>
          {speed && !downloading && <span role="status">{speed}</span>}
          {items.length > 0 && !cfg.settings?.Enabled && (
            <span>启用代理后可测速</span>
          )}
        </div>
        {items.length === 0 && <p>暂无节点</p>}
        <GridTable
          name="proxy-nodes"
          headers="节点名称|协议|传输方式|UDP|实时延迟|平均延迟|失败率|操作"
        >
          {sorted.map((n) => {
            const test = samples.get(n.Name);
            return (
              <tr key={n.Name}>
                <td>
                  <label>
                    <input
                      type="checkbox"
                      checked={chosen.includes(n.Name)}
                      disabled={chosen.length >= 20 && !chosen.includes(n.Name)}
                      onChange={(e) =>
                        pick(
                          e.target.checked
                            ? [...chosen, n.Name]
                            : chosen.filter((x) => x !== n.Name),
                        )
                      }
                    />
                    <span>{n.Name}</span>
                  </label>
                </td>
                <td>{n.Type?.toUpperCase()}</td>
                <td>{n.Network || "默认"}</td>
                <td>
                  <Badge>{n.UDP ? "开启" : "关闭"}</Badge>
                </td>
                <td
                  className="latency-cell"
                  title={
                    test?.error ||
                    (test?.Delay
                      ? "首次 " +
                        test.FirstMS +
                        " ms · 第二次 " +
                        test.SecondMS +
                        " ms"
                      : undefined)
                  }
                >
                  {test ? (
                    test.Delay > 0 ? (
                      <Badge tone="ok">{test.Delay} ms</Badge>
                    ) : (
                      <Badge tone="danger">
                        {test.error ? "测速失败" : "超时或失败"}
                      </Badge>
                    )
                  ) : testing.includes(n.Name) ? (
                    <Badge tone="accent">测速中…</Badge>
                  ) : (
                    "—"
                  )}
                  {test?.GoogleTLS && (
                    <details className="node-cert">
                      <summary>{test.GoogleTLS.Verified ? "证书链通过" : "证书验证失败"}</summary>
                      <div>www.gstatic.com · 节点出口</div>
                      {test.GoogleTLS.Verified && <>
                        <div>到期日（UTC）{test.GoogleTLS.Expires}</div>
                        <div>内嵌 SCT {test.GoogleTLS.EmbeddedSCTs < 0 ? "无法解析" : test.GoogleTLS.EmbeddedSCTs + " 条"}</div>
                        <div>SHA-256 <code>{test.GoogleTLS.SHA256}</code></div>
                      </>}
                      <p>网关验证证书链和域名。SCT 仅统计数量。若浏览器提示证书透明度错误，请检查浏览器版本和更新，保留证书验证。</p>
                    </details>
                  )}
                  {test?.QUIC && (
                    <div title="上次手动测速通过该节点访问 www.gstatic.com 的 UDP 443 握手结果，仅代表该目标">
                      <Badge tone={test.QUIC === "ok" ? "ok" : "warning"}>
                        {test.QUIC === "ok" ? "QUIC 可用" : test.QUIC === "unsupported" ? "未启用 UDP" : "QUIC 未通过"}
                      </Badge>
                    </div>
                  )}
                </td>
                <td
                  title={
                    test?.median
                      ? "最近 " +
                        test.history?.length +
                        " 次 · 成功样本中位数 " +
                        test.median +
                        " ms · 最慢 " +
                        test.peak +
                        " ms"
                      : undefined
                  }
                >
                  {test?.mean ? test.mean + " ms" : "—"}
                </td>
                <td>
                  {test?.failure != null ? (
                    <Badge tone={test.failure ? "warning" : "ok"}>
                      {test.failure}%
                    </Badge>
                  ) : (
                    "—"
                  )}
                </td>
                <td>
                  <div className="actions">
                    <B data-action="check"
                      variant="outline"
                      disabled={!enabled || testing.length > 0}
                      onClick={() => measure([n.Name], false, true)}
                    >
                      测速及检测 QUIC
                    </B>
                    <B data-action="edit"
                      variant="outline"
                      onClick={() => {
                        set(n);
                        open(true);
                      }}
                    >
                      编辑
                    </B>
                    <B
                      variant="destructive"
                      onClick={() =>
                        confirm("确定删除此节点？") &&
                        change({ Edit: "delete", Original: n.Name })
                      }
                    >
                      删除
                    </B>
                  </div>
                </td>
              </tr>
            );
          })}
        </GridTable>
      </Card>
      <div className="pair">
        <Card title="分组选择" icon={Layers}>
          <ul className="card-grid">
            {selectors.map(([k, v]) => (
              <InfoCard key={k}>
                <h3>{k}</h3>
                <select
                  aria-label={k}
                  value={v.Now}
                  onChange={(e) =>
                    run(
                      "proxy/groups/" + encodeURIComponent(k) + "/selection",
                      { Node: e.target.value },
                      "PUT",
                    )
                  }
                >
                  {v.All?.map((n: string) => (
                    <option key={n}>{n}</option>
                  ))}
                </select>
              </InfoCard>
            ))}
          </ul>
          {!selectors.length && (
            <div className="group-empty">
              {Object.keys(groups).length ? "暂无可手动切换的分组" : "暂无运行分组"}
            </div>
          )}
        </Card>
        <Card
          title="分流规则"
          icon={Route}
          action={
            <B variant="outline" onClick={() => showRule(true)}>
              <Plus size={15} />
              添加规则
            </B>
          }
        >
          <GridTable name="rules" headers="类型|匹配内容|目标|操作">
            {rules.map((r, i) => (
              <tr key={i}>
                <td>{r.split(",")[0]}</td>
                <td>{r.split(",").slice(1, -1).join(",") || "其余流量"}</td>
                <td>{r.split(",").at(-1)}</td>
                <td>
                  <div className="actions rule-actions">
                    <B
                      variant="outline"
                      title="上移"
                      disabled={i === 0}
                      onClick={() => move(i, i - 1)}
                    >
                      <ArrowUp size={15} />
                    </B>
                    <B
                      variant="outline"
                      title="下移"
                      disabled={i === rules.length - 1}
                      onClick={() => move(i, i + 1)}
                    >
                      <ArrowDown size={15} />
                    </B>
                    <B
                      variant="destructive"
                      title="移除规则"
                      onClick={() => update(rules.filter((_, j) => i !== j))}
                    >
                      <Trash2 size={15} />
                    </B>
                  </div>
                </td>
              </tr>
            ))}
          </GridTable>
          {addingRule && (
            <Editor title="添加规则" close={() => showRule(false)}>
              <form
                className="inline-form"
                onSubmit={submit((v) => {
                  const rule = [
                    v.type,
                    ...(v.type === "MATCH" ? [] : [v.value]),
                    v.action,
                  ].join(",");
                  const next = [...rules];
                  next.splice(
                    v.type !== "MATCH" && next.at(-1)?.startsWith("MATCH,")
                      ? -1
                      : next.length,
                    0,
                    rule,
                  );
                  update(next);
                  showRule(false);
                })}
              >
                <div className="fields rule-fields">
                  <label>
                    匹配类型
                    <select name="type">
                      {[
                        "DOMAIN-SUFFIX",
                        "DOMAIN-KEYWORD",
                        "DST-PORT",
                        "DOMAIN",
                        "IP-CIDR",
                        "IP-CIDR6",
                        "MATCH",
                      ].map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </label>
                  {field("域名或网段", "value")}
                  <label>
                    转发目标
                    <select name="action">
                      {names.map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </label>
                </div>
                <div className="edit-actions">
                  <B type="button" variant="outline" onClick={() => showRule(false)}>取消</B>
                  <B><Plus size={16} />加入列表</B>
                </div>
              </form>
            </Editor>
          )}
          {JSON.stringify(rules) !== JSON.stringify(cfg.rules || []) && (
            <Badge tone="warning">规则待应用</Badge>
          )}
          <div className="edit-actions">
          <B type="button" variant="outline" disabled={JSON.stringify(rules) === JSON.stringify(cfg.rules || [])}
             onClick={() => update(cfg.rules || [])}>取消</B>
          <B
            disabled={
              !rules.length ||
              JSON.stringify(rules) === JSON.stringify(cfg.rules || [])
            }
            onClick={() => change({ Edit: "rules", Rules: rules })}
          >
            {review ? "预览规则" : "保存规则"}
          </B>
          </div>
        </Card>
      </div>
      {editor && !reviewing && (
        <Editor
          title={edit.Name ? "修改节点 · " + edit.Name : "添加节点"}
          wide
          close={close}
        >
          <div id="node-editor">
            <form
              key={edit.Name || "add"}
              onSubmit={submit((v) =>
                change({
                  Edit: "node",
                  Original: edit.Name || "",
                  TransportEdit: true,
                  Item: {
                    Name: v.Name,
                    Type: v.Type,
                    Server: v.Server,
                    Username: v.Username,
                    Password: v.Password,
                    UUID: v.UUID,
                    Cipher: v.Cipher,
                    SNI: v.SNI,
                    Servername: v.Servername,
                    AlterID: Number(v.AlterID),
                    Network: v.Network,
                    WS:
                      v.Network === "ws" && (v.Path || v.Host)
                        ? { Path: v.Path, Headers: { Host: v.Host } }
                        : undefined,
                    GRPC:
                      v.Network === "grpc" && v.Service
                        ? { Service: v.Service }
                        : undefined,
                    Port: Number(v.Port),
                    TLS: !!v.TLS,
                    UDP: !!v.UDP,
                  },
                }),
              )}
            >
              <div className="fields node-fields">
                <label>
                  节点名
                  <input
                    name="Name"
                    defaultValue={edit.Name}
                    readOnly={!!edit.Name}
                    required
                  />
                </label>
                <label>
                  协议
                  <select name="Type" defaultValue={edit.Type}>
                    {["http", "socks5", "ss", "trojan", "vmess", "vless"].map(
                      (x) => (
                        <option key={x}>{x}</option>
                      ),
                    )}
                  </select>
                </label>
                {field(
                  "服务器",
                  "Server",
                  "",
                  "text",
                  !edit.Name,
                  edit.Name ? "留空沿用" : "域名或地址",
                )}
                {field("端口", "Port", edit.Port, "number", true)}
                {field("用户名", "Username")}
                {field("密码", "Password", "", "password")}
                {field("UUID", "UUID", "", "password")}
                {field("加密方式", "Cipher")}
                {field("TLS 服务名", "SNI")}
                <label>
                  传输方式
                  <select name="Network" defaultValue={edit.Network || ""}>
                    <option value="">协议默认</option>
                    <option value="tcp">TCP</option>
                    <option value="ws">WebSocket</option>
                    <option value="grpc">gRPC</option>
                  </select>
                </label>
                {field("Server Name", "Servername")}
                {field(
                  "VMess Alter ID",
                  "AlterID",
                  edit.AlterID || 0,
                  "number",
                )}
                {field("WebSocket 路径", "Path")}
                {field("WebSocket Host", "Host")}
                {field("gRPC 服务名", "Service")}
                <div className="options">
                  {check("TLS", "TLS", edit.TLS)}
                  {check("UDP", "UDP", edit.UDP)}
                </div>
              </div>
              {edit.Name && <p>敏感字段留空沿用原值</p>}
              <div className="edit-actions">
                <B type="button" variant="outline" onClick={close}>取消</B>
                <B>{review ? "预览节点变更" : "保存节点"}</B>
              </div>
            </form>
          </div>
        </Editor>
      )}
    </>
  );
}
export function Preflight({ read }: { read: (path: string) => Promise<any> }) {
  const [report, store] = useState<D>(),
    [busy, toggle] = useState(false),
    [msg, say] = useState("");
  return (
    <>
      <div className="checks">
        <B data-action="check"
          type="button"
          disabled={busy}
          variant="outline"
          onClick={async () => {
            toggle(true);
            say("");
            store(undefined);
            try {
              store(await read("system/preflight"));
            } catch (e: any) {
              say(e.message);
            } finally {
              toggle(false);
            }
          }}
        >
          {busy ? "检测中…" : "检测网络环境"}
        </B>
      </div>
      {(msg || report) && (
        <OperationDialog
          title={msg ? "检测失败" : "网络环境检测"}
          wide={!!report}
          failed={!!msg}
          close={() => {
            say("");
            store(undefined);
          }}
        >
          {msg ||
            (report && (
              <>
                <p>SSH 监听端口　{report.sshPort || <Badge>未检测到</Badge>}</p>
                {report.checks.map((r: D) => (
                  <Line key={r.name} title={r.name}>
                    {r.ok ? (
                      <Badge tone="ok">通过</Badge>
                    ) : (
                      <>
                        <Badge tone={r.required ? "danger" : "warning"}>
                          {r.required ? "旁路受限" : r.live ? "未通过" : "可选"}
                        </Badge>{" "}
                        {r.note}
                      </>
                    )}
                  </Line>
                ))}
                {report.warnings.map((v: string) => (
                  <p key={v} className="alert">
                    {v}
                  </p>
                ))}
              </>
            ))}
        </OperationDialog>
      )}
    </>
  );
}
function networkPrefix(value?: string) {
  if (!value) return "";
  const [ip, bits] = value.split("/");
  const net = ip
    .split(".")
    .map(
      (v, i) =>
        Number(v) &
        (255 << Math.max(0, Math.min(8, 8 * (i + 1) - Number(bits)))),
    );
  return net.join(".") + "/" + bits;
}
function deviceRows(
  net: D,
  clients: D[],
  device: string,
  network: string,
  router: string,
) {
  const rows = new Map<string, D>();
  for (const client of clients)
    rows.set(client.IP, { ...client, registered: true });
  const [prefix, bits] = network.split("/");
  const local = new Set(
    (net.interfaces || []).flatMap((d: D) =>
      (d.ips || []).map((ip: string) => ip.split("/")[0]),
    ),
  );
  for (const n of net.neighbors || []) {
    if (
      !device ||
      !bits ||
      n.dev !== device ||
      !n.lladdr ||
      !/^\d+(?:\.\d+){3}$/.test(n.dst) ||
      n.dst === router ||
      local.has(n.dst) ||
      networkPrefix(n.dst + "/" + bits) !== network ||
      n.dst === prefix ||
      /FAILED|INCOMPLETE/.test(String(n.state))
    )
      continue;
    const row = rows.get(n.dst) || { IP: n.dst, MAC: n.lladdr };
    rows.set(n.dst, { ...row, observed: n.lladdr });
  }
  return Array.from(rows.values()).sort((a, b) =>
    a.IP.localeCompare(b.IP, "en", { numeric: true }),
  );
}
function HostAddress({info,run,admin}:{info:D;run:Call;admin:boolean}) {
  const [draft,setDraft] = useState<string | null>(null);
  const prefix = info.network?.split("/")[1];
  return (
    <Card title="本机 IPv4" icon={EthernetPort} action={admin && !info.reason && draft===null &&
      <B data-action="edit" type="button" variant="outline" onClick={()=>setDraft(info.address)}>设置固定 IP</B>}>
      <div className="actions">
        <strong>{info.address || "—"}{prefix && "/"+prefix}</strong>
        {info.method && <Badge>{info.method}</Badge>}
        <span>{[info.interface,info.manager].filter(Boolean).join(" · ")}</span>
        {info.gateway && <span>上级网关 {info.gateway}</span>}
      </div>
      {info.reason ? <p className="hint">{info.reason}</p> : draft!==null && (
        <form className="stack" onSubmit={e=>{
          e.preventDefault();
          run("changes/plan",{Settings:{Kind:"address",LAN:draft.trim(),Interface:info.interface,Original:info.address}});
        }}>
          <p className="hint">选择 {info.network} 内未占用的地址，并在路由器上保留该地址。网关和 DNS 保持不变。</p>
          <div className="actions">
            <input aria-label="固定 IPv4 地址" style={{maxWidth:210}} required autoFocus value={draft} onChange={e=>setDraft(e.target.value)} />
          </div>
          <div className="edit-actions">
            <B type="button" variant="outline" onClick={()=>setDraft(null)}>取消</B>
            <B disabled={!draft.trim() || (draft.trim()===info.address && info.method!=="DHCP")}>保存固定 IP</B>
          </div>
        </form>
      )}
    </Card>
  );
}

function Network({ data, run, read, dns, probing, checkDNS, admin }: Props) {
  const net = data.net || {},
    saved = data.change?.network?.settings || {},
    options = (net.interfaces || []).flatMap((d: D) =>
      (d.ips || [])
        .filter((ip: string) => ip.includes(".") && !ip.includes(":"))
        .map((ip: string) => ({ device: d.name, ip })),
    );
  const gw = net.routes?.find((r: D) => r.dst === "default");
  const [gateway, setGateway] = useState(!!saved.Gateway),
    [clients, set] = useState<D[]>(saved.Clients || []),
    [draft, edit] = useState<D>({}),
    [selectedLAN, choose] = useState<string | undefined>(undefined);
  const [deviceEditor, openDevice] = useState(false);
  const beginDevice = (value: D) => {
    edit(value);
    selectPolicy(value.Policy || "direct");
    openDevice(true);
  };
  const [networkEditor, openNetwork] = useState(false);
  const [enabledDraft, setEnabledDraft] = useState<boolean>();

  const lan =
    selectedLAN ??
    (saved.LAN ||
      options.find((x: D) => x.device === gw?.dev)?.ip.split("/")[0] ||
      options[0]?.ip.split("/")[0] ||
      "");
  const iface = options.find((x: D) => x.ip.startsWith(lan + "/"));
  const cidr = networkPrefix(iface?.ip);
  const plan = (s: D) =>
    run("changes/plan", { Settings: { Kind: "network", ...s } });
  const [dnsOn, enableDNS] = useState(!!saved.DNS);
  const [manualMode, chooseMode] = useState("");
  const suggested = data.hardware?.suggest;
  const preferred = suggested==="tun" && !gateway ? "explicit" : suggested;
  const workMode = manualMode || saved.WorkMode || (saved.Interface ? "tproxy" : preferred || "tproxy");
  const [smartDNS, setSmartDNS] = useState(!!saved.SmartDNS);
  const [ipv6On, setIPv6On] = useState(!!saved.IPv6);
  const [autoIPv6, setAutoIPv6] = useState(!!saved.AutoIPv6);
  const plain = workMode === "explicit";
  const [viaProxy, useMihomo] = useState(!!saved.ViaProxy && !saved.SmartDNS);
  const [policy, selectPolicy] = useState("off");
  const devices = deviceRows(
    net,
    clients,
    saved.Interface || iface?.device,
    saved.CIDR || cidr,
    saved.Router || gw?.gateway,
  );
  const modeChanged = gateway !== !!saved.Gateway;
  const enableOnSave = enabledDraft ?? (networkEditor || !!saved.Enabled || modeChanged || saved.WorkMode === "explicit");
  const emptySelection = !gateway && !clients.some((c) => c.Policy !== "off");
  function setPolicy(row: D, next: string) {
    const rest = clients.filter((c) => c.IP !== row.IP);
    if (!next) {
      set(rest);
      return;
    }
    const { IP, MAC, Name } = row;
    set([
      ...rest,
      {
        IP,
        MAC,
        Name,
        Policy: next,
        Failure:
          next === "proxy" ? row.Failure || saved.Failure || "block" : "",
        DNS: next !== "deny" && !!(row.DNS ?? (gateway && saved.DNS)),
      },
    ]);
  }
  const dirty =
    modeChanged ||
    JSON.stringify(clients) !== JSON.stringify(saved.Clients || []);
  const firstSetup = !saved.Interface || !saved.LAN || !saved.CIDR;
  const [editingSettings, setEditingSettings] = useState(false);
  const needsSetup = firstSetup && (dirty || networkEditor);
  const showSettings = editingSettings || needsSetup;
  const networkForm = (
    <form
      id="network-plan"
      className="pair"
      onSubmit={submit((v) =>
        plan({
          ...v,
          Interface: iface?.device || "",
          LAN: lan,
          Clients: clients,
          IPv4: true,
          Gateway: gateway,
          NAT: gateway || !!v.NAT,
          WorkMode: workMode,
          DNS: !plain && dnsOn,
          IPv6: !plain && gateway && !!v.IPv6,
          AutoIPv6: !plain && gateway && enableOnSave && !!v.IPv6 && dnsOn && smartDNS && autoIPv6,
          SmartDNS: !plain && dnsOn && smartDNS,
          ViaProxy: !plain && dnsOn && (smartDNS || viaProxy),
          Enabled: !plain && enableOnSave,
          Cache: Number(v.Cache || 256),
        }),
      )}
    >
      <Card title="网关设置" action={<Preflight read={read} />}>
        <div className="options">
          <label>
            工作模式
            <select
              value={workMode}
              onChange={(e) => {
                chooseMode(e.target.value);
                if (gateway && plain && e.target.value !== "explicit" && !dnsOn) {
                  enableDNS(true);
                  setSmartDNS(true);
                }
              }}
            >
              <option value="tproxy">TProxy{preferred==="tproxy" ? "（推荐）" : ""}</option>
              <option value="tun" disabled={!gateway}>
                TUN{preferred==="tun" ? "（推荐）" : "（整段接管）"}
              </option>
              <option value="explicit">普通代理{preferred==="explicit" ? "（推荐）" : ""}</option>
            </select>
          </label>
          {!plain && gateway && (data.hardware?.tproxy!==false || saved.IPv6) && (
            <SwitchRow
              label="IPv6 接管"
              name="IPv6"
              checked={ipv6On}
              onChange={(e) => setIPv6On(e.target.checked)}
            />
          )}
          {!plain && gateway && ipv6On && dnsOn && smartDNS && (
            <SwitchRow label="IPv6 自动接管" name="AutoIPv6" checked={autoIPv6}
              onChange={(e) => setAutoIPv6(e.target.checked)} />
          )}
          <div hidden={plain}>
            <SwitchRow
              label="启用网关"
              name="Enabled"
              checked={enableOnSave}
              onChange={e => {
                setEnabledDraft(e.target.checked);
                if (e.target.checked && gateway && !dnsOn) {
                  enableDNS(true);
                  setSmartDNS(true);
                }
              }}
            />
          </div>
          {!gateway && (
            <SwitchRow label="回程 NAT" name="NAT" defaultChecked={saved.NAT} />
          )}
        </div>
        <div className="fields fields-3">
          <label>
            LAN 入口
            <select
              value={lan}
              required
              onChange={(e) => choose(e.target.value)}
            >
              <option value="">选择本机接口</option>
              {options.map((o: D) => (
                <option key={o.ip} value={o.ip.split("/")[0]}>
                  {o.device} · {o.ip}
                </option>
              ))}
            </select>
          </label>
          <Fragment key={lan}>
            {field("LAN 网段", "CIDR", cidr || saved.CIDR, "text", true)}
            {field("上级路由地址", "Router", gw?.gateway || saved.Router)}
          </Fragment>
        </div>
        {gateway && !plain && (
          <p className="alert">
            终端网关{dnsOn ? "和 DNS" : ""}设为 {lan || "本机 LAN 地址"}
            ，主路由保留 WAN 默认路由。
          </p>
        )}
        <details>
          <summary>实际路由</summary>{" "}
          <pre>{JSON.stringify(net.routes, null, 2) || "iproute2 不可用"}</pre>
        </details>
        {gateway && (
          <label>
            代理故障
            <select name="Failure" defaultValue={saved.Failure || "direct"}>
              <option value="direct">直连</option>
              <option value="block">阻断</option>
            </select>
          </label>
        )}
      </Card>
      {plain ? (
        <Card title="HTTP / SOCKS5">
          <p>
            关闭局域网接管和
            DNS。终端需手动配置代理，监听地址和授权在代理总览设置。
          </p>
        </Card>
      ) : (
        <Card title="DNS">
          <div className="options">
            <SwitchRow
              label="受限 DNS"
              name="DNS"
              checked={dnsOn}
              onChange={(e) => enableDNS(e.target.checked)}
            />
            {dnsOn && (
              <SwitchRow
                label="智能分流"
                name="SmartDNS"
                checked={smartDNS}
                onChange={(e) => setSmartDNS(e.target.checked)}
              />
            )}
            <div hidden={!dnsOn || smartDNS}>
              <SwitchRow
                label="Mihomo DNS"
                name="ViaProxy"
                checked={viaProxy}
                onChange={(e) => useMihomo(e.target.checked)}
              />
            </div>
          </div>
          <div hidden={!dnsOn}>
            {smartDNS && <small>代理名单通过节点加密解析，直连名单使用本地上游。其他域名优先本地解析，境外或异常地址再用加密 DNS 复查。</small>}
            <div className="fields">
              <div hidden={viaProxy || smartDNS}>
                {field(
                  "主 DNS",
                  "Upstream",
                  saved.Upstream,
                  "text",
                  dnsOn && !viaProxy && !smartDNS,
                  "公网 IPv4",
                )}
              </div>
              {field(
                "备用 DNS",
                "DNSFallback",
                saved.DNSFallback,
                "text",
                false,
                "公网 IPv4",
              )}
            </div>
            <details className="dns-extra">
              <summary>高级解析</summary>
              <div className="fields">
                {field("缓存条数", "Cache", saved.Cache || 256, "number")}
                {field(
                  "探测域名",
                  "TestDomain",
                  saved.TestDomain || "example.com",
                )}
                {field("内部后缀", "Domain", saved.Domain)}
                {field("内部 DNS", "Resolver", saved.Resolver)}
                {field("反向解析网段", "ReverseCIDR", saved.ReverseCIDR)}
                {field("尾网后缀", "TailDomain", saved.TailDomain)}
                {field("尾网 DNS", "TailResolver", saved.TailResolver)}
                {field("内部探测域名", "InternalTest", saved.InternalTest)}
              </div>
            </details>
          </div>
          {saved.Enabled && saved.DNS && (
            <Line title="DNS 探测">
              <Badge>
                {data.change?.runtime?.dnsFailed
                  ? "异常，请检查上游"
                  : data.change?.runtime?.dns
                    ? "已运行"
                    : "未运行"}
              </Badge>{" "}
              · {dates(data.change?.runtime?.lastProbe)}
            </Line>
          )}
          {saved.Enabled && saved.Gateway && saved.SmartDNS && (
            <TrustedDNSStatus status={data.change?.runtime?.trustedDNS} />
          )}
        </Card>
      )}
      <div className="panel lan-confirm">
        <small>
          {!plain && (gateway && ipv6On && dnsOn && smartDNS && autoIPv6
            ? "保存后向整个局域网通告 IPv6 网关和 DNS。故障时撤回，断电后通告 36 秒到期。部分终端仍可能使用主路由。"
            : "自动接管需开启整段接管、IPv6 和智能 DNS。加密 DNS 可能绕过分流。")}
          {dnsOn && "备用 DNS 可直连。"}
        </small>
        <div className="edit-actions">
        <B
          type="button"
          variant="outline"
          onClick={() => {
            setEnabledDraft(undefined);
            if (dirty) {
              setGateway(!!saved.Gateway);
              set(saved.Clients || []);
            }
            choose(undefined);
            enableDNS(!!saved.DNS);
            useMihomo(!!saved.ViaProxy && !saved.SmartDNS);
            chooseMode("");
            setSmartDNS(!!saved.SmartDNS);
            setIPv6On(!!saved.IPv6);
            setAutoIPv6(!!saved.AutoIPv6);
            openNetwork(false);
            setEditingSettings(false);
          }}
        >
          取消
        </B>
        <B>{plain || enableOnSave ? "保存并生效" : "保存配置"}</B>
        </div>
      </div>
    </form>
  );
  return (
    <>
      <Card
        title="上网模式"
        icon={NetworkIcon}
        action={
          <div className="lan-tools">
            <div className="mode-choice" role="group" aria-label="上网模式">
              {[true, false].map((all) => (
                <button
                  type="button"
                  key={String(all)}
                  aria-pressed={gateway === all}
                  onClick={() => {
                    if (gateway === all) return;
                    setGateway(all);
                    setEnabledDraft(undefined);
                    if (all && !dnsOn) {
                      enableDNS(true);
                      setSmartDNS(true);
                    }
                    if (all && suggested === "tun") chooseMode("tun");
                    else if (plain || (!all && workMode === "tun")) chooseMode("tproxy");
                  }}
                >
                  {all ? "整段接管" : "指定设备"}
                </button>
              ))}
            </div>
            <Badge
              tone={
                data.change?.runtime?.degraded
                  ? "warning"
                  : saved.Enabled
                    ? "ok"
                    : "neutral"
              }
            >
              {data.change?.runtime?.degraded
                ? "已降级"
                : saved.Enabled
                  ? "已启用"
                  : "未启用"}
            </Badge>
            {saved.Enabled ? (
              <B
                variant="outline"
                disabled={dirty || editingSettings}
                onClick={() => plan({ ...saved, Enabled: false })}
              >
                停用网关
              </B>
            ) : (
              !networkEditor &&
              !showSettings && (
                <B variant="outline" onClick={() => openNetwork(true)}>
                  启用网关
                </B>
              )
            )}
          </div>
        }
      >
        <p className="lan-mode-hint">
          {saved.WorkMode === "explicit"
            ? "普通代理 · HTTP / SOCKS5"
            : gateway
              ? "未指定策略的设备默认智能分流"
              : "仅接管已指定策略的设备"}
          {modeChanged && (enableOnSave && !plain ? " · 保存后启用" : " · 保存后不接管")}
        </p>
      </Card>
      <Card
        title={"设备列表 · " + devices.length}
        icon={Monitor}
        action={
          <B data-action="edit" onClick={() => beginDevice({})}>
            <Plus size={15} />
            添加设备
          </B>
        }
      >
        {devices.length > 0 && (
          <GridTable
            name="clients"
            headers="IPv4|备注|MAC|上网策略|代理故障|DNS 权限|操作"
          >
            {devices.map((v) => {
              const now = v.observed;
              const allowsDNS = v.registered ? v.DNS : gateway && saved.DNS;
              return (
                <tr key={v.IP}>
                  <td>{v.IP}</td>
                  <td>{v.Name || "—"}</td>
                  <td>
                    {v.MAC || "—"}{" "}
                    {now &&
                      v.MAC &&
                      v.MAC.toLowerCase() !== now.toLowerCase() && (
                        <Badge tone="warning">MAC 地址变化，请复核</Badge>
                      )}
                  </td>
                  <td>
                    <select
                      aria-label={v.IP + " 上网策略"}
                      value={v.Policy || ""}
                      onChange={(e) => setPolicy(v, e.target.value)}
                    >
                      <option value="">
                        {gateway ? "默认分流" : "未指定"}
                      </option>
                      <option value="proxy">规则代理</option>
                      <option value="direct">直连</option>
                      <option value="mesh">仅组网</option>
                      <option value="deny">禁止转发</option>
                      {v.Policy === "off" && (
                        <option value="off">
                          {gateway ? "禁止转发" : "不接管"}
                        </option>
                      )}
                    </select>
                  </td>
                  <td>
                    {v.Policy !== "proxy"
                      ? "—"
                      : v.Failure === "block"
                        ? "阻断"
                        : v.Failure === "direct"
                          ? "直连"
                          : "—"}
                  </td>
                  <td>
                    <Badge tone={allowsDNS ? "ok" : "neutral"}>
                      {allowsDNS ? "允许" : "关闭"}
                    </Badge>
                  </td>
                  <td>
                    <div className="actions">
                      <B data-action="edit"
                        variant="outline"
                        onClick={() =>
                          beginDevice(
                            v.registered
                              ? v
                              : {
                                  ...v,
                                  Policy: gateway ? "proxy" : "direct",
                                  Failure: saved.Failure || "block",
                                  DNS: allowsDNS,
                                },
                          )
                        }
                      >
                        {v.registered ? "编辑" : "设置"}
                      </B>
                      {v.registered && (
                        <B
                          variant="destructive"
                          onClick={() => setPolicy(v, "")}
                        >
                          移除
                        </B>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
          </GridTable>
        )}
        {!devices.length && <p className="lan-empty">暂无设备</p>}
      </Card>
      {deviceEditor && (
        <Editor title="设备策略" close={() => openDevice(false)}>
          <form
            key={draft.IP || "new"}
            onSubmit={submit((v, f) => {
              set([
                ...clients.filter((c) => c.IP !== v.IP && c.IP !== draft.IP),
                { ...v, DNS: policy !== "deny" && !!v.DNS },
              ]);
              openDevice(false);
              edit({});
              f.reset();
            })}
          >
            <div className="fields fields-3 device-fields">
              {field("设备 IPv4", "IP", draft.IP, "text", true)}
              {field("备注", "Name", draft.Name)}
              {field("MAC 地址", "MAC", draft.MAC)}
              <label>
                策略
                <select
                  name="Policy"
                  value={policy}
                  onChange={(e) => selectPolicy(e.target.value)}
                >
                  <option value="deny">禁止转发</option>
                  {draft.Policy === "off" && (
                    <option value="off">
                      {gateway ? "禁止转发（原策略）" : "不接管"}
                    </option>
                  )}
                  <option value="proxy">规则代理</option>
                  <option value="direct">直连</option>
                  <option value="mesh">仅组网</option>
                </select>
              </label>
              {policy === "proxy" && (
                <label>
                  代理故障
                  <select
                    name="Failure"
                    required
                    defaultValue={draft.Failure || ""}
                  >
                    <option value="">请选择</option>
                    <option value="block">阻断受管连接</option>
                    <option value="direct">允许直连，流量将绕过代理</option>
                  </select>
                </label>
              )}
              <SwitchRow
                label="局域网 DNS"
                disabled={policy === "deny" || policy === "off"}
                name="DNS"
                defaultChecked={draft.DNS}
              />
            </div>
            <div className="edit-actions">
              <B type="button" variant="outline" onClick={() => openDevice(false)}>取消</B>
              <B>加入列表</B>
            </div>
          </form>
        </Editor>
      )}
      {!showSettings && !firstSetup && (dirty || networkEditor) && (
        <form
          className="panel lan-confirm"
          onSubmit={submit((v) =>
            plan({
              ...saved,
              Gateway: gateway,
              NAT: gateway || !!saved.NAT,
              Failure: saved.Failure || "direct",
              Router: saved.Router || gw?.gateway,
              Devices: [],
              Clients: clients,
              WorkMode: networkEditor || !gateway || saved.WorkMode === "explicit" ? "tproxy" : saved.WorkMode,
              IPv6: gateway && !!saved.IPv6,
              AutoIPv6: enableOnSave && gateway && !!saved.AutoIPv6,
              Enabled: enableOnSave,
              IPv4: true,
            }),
          )}
        >
          <span>
            {emptySelection
              ? "请先指定设备策略"
              : networkEditor
                ? "启用网关"
                : gateway
                  ? "整段接管"
                  : "指定设备"}{" "}
            · {saved.CIDR}
          </span>
          <div className="edit-actions">
            <B type="button" variant="outline" onClick={() => {
              setGateway(!!saved.Gateway);
              set(saved.Clients || []);
              openNetwork(false);
            }}>取消</B>
            <B disabled={emptySelection}>{enableOnSave ? "保存并生效" : "保存配置"}</B>
          </div>
        </form>
      )}
      {data.hostIP && <HostAddress key={data.change?.revision} info={data.hostIP} run={run} admin={admin} />}
      {showSettings ? (
        networkForm
      ) : (
        <div className="pair">
          <Card
            title="旁路网关"
            icon={Router}
            action={
              <EditToggle
                label="网络设置"
                open={showSettings}
                set={setEditingSettings}
              />
            }
          >
            <Line title="工作模式">
              {saved.WorkMode === "explicit"
                ? "普通代理"
                : saved.Enabled
                  ? (saved.WorkMode === "tun" ? "TUN" : "TProxy") +
                    (saved.IPv6 ? " · IPv6" : "")
                  : "—"}
            </Line>
            <Line title="当前策略">
              <Badge tone={saved.Enabled ? "ok" : "neutral"}>
                {saved.Enabled
                  ? saved.Gateway
                    ? "整段接管"
                    : "指定设备"
                  : "关闭"}
              </Badge>
            </Line>
            <Line title="LAN 入口">
              {saved.LAN || <Badge tone="neutral">未配置</Badge>}
            </Line>
            <Line title="上级网关">{gw?.gateway || "—"}</Line>
            {saved.IPv6 && <Line title="IPv6 自动接管">
              {saved.AutoIPv6 ? data.change?.runtime?.ipv6Announcement || "等待通告" : "已关闭"}
            </Line>}
            <Line title="LAN 网段">{saved.CIDR || "—"}</Line>
            <Line title="DNS 服务">
              <Badge>
                {data.change?.runtime?.dnsFailed
                  ? "异常"
                  : saved.Enabled && saved.DNS
                    ? saved.SmartDNS
                      ? "智能分流"
                      : "已启用"
                    : "关闭"}
              </Badge>
            </Line>
            {saved.Enabled && saved.Gateway && saved.SmartDNS && (
              <TrustedDNSStatus status={data.change?.runtime?.trustedDNS} />
            )}
            <div className="actions">
              <Preflight read={read} />
            </div>
          </Card>
          <Card
            title="系统 DNS"
            icon={Globe}
            art="globe"
            action={
              <B data-action="check"
                type="button"
                variant="outline"
                disabled={probing}
                onClick={checkDNS}
              >
                {probing ? "检测中…" : "重新检测"}
              </B>
            }
          >
            {dns?.error ? (
              <Badge tone="warning">检测失败</Badge>
            ) : dns ? (
              <>
                <Line title="配置来源">{dns.Source}</Line>
                {dns.Servers.map((v: D, i: number) => (
                  <Line
                    key={v.Address}
                    title={(i === 0 ? "首选 " : "备用 ") + v.Address}
                  >
                    <Badge tone={v.OK ? "ok" : "danger"}>
                      {v.OK ? "可用 · " + v.Millis + " ms" : "解析失败"}
                    </Badge>
                  </Line>
                ))}
                {!dns.Servers.length && (
                  <Badge tone="warning">未发现 DNS 服务器</Badge>
                )}
                <small>最近检测 {dates(dns.Checked)} · 每分钟自动检测</small>
              </>
            ) : (
              <span>读取中…</span>
            )}
          </Card>
        </div>
      )}
    </>
  );
}
function Components({ data, run, read, admin }: Props) {
  const v = data.components || {};
  const [info, showInfo] = useState("");
  const names: Record<string, string> = {
    gateway: "管理平台",
    tailscale: "Tailscale",
    mihomo: "Mihomo",
    dns: "局域网 DNS",
    agent: "网络管理",
    recovery: "恢复守护",
  };
  const version = (k: string) =>
    String(v[k] || "").match(/v?\d+\.\d+\.\d+(?:[-+][\w.-]+)?/)?.[0] || v[k];
  const [pending, setPending] = useState("");
  async function toggleUpdate(k: string, enabled: boolean) {
    if (pending) return;
    if (
      enabled &&
      !confirm(
        "开启 " +
          names[k] +
          " 自动更新？服务器每天凌晨 4 点尝试安装官方最新稳定版，可能短暂中断服务。维护条件不满足时跳过。",
      )
    )
      return;
    const path = "components/" + k + "/auto";
    setPending(k);
    try {
      await run(path, { Name: enabled ? "on" : "off", Confirm: path });
    } finally {
      setPending("");
    }
  }
  const [installing, setInstalling] = useState("");
  async function installNow(k: string, target: string) {
    if (installing || !target) return;
    const path = "components/" + k + "/update";
    setInstalling(k);
    try {
      await run(path, { Confirm: path, Name: target });
    } finally {
      setInstalling("");
    }
  }
  function restart(k: string) {
    if (!confirm("重启将中断相关服务，确认继续？")) return;
    const path = "components/" + k + "/restart";
    showInfo("");
    run(path, { Confirm: path });
  }
  return (
    <>
      <div className="service-tools">
        <h2>
          <Server size={18} />
          本机服务
        </h2>
        <Preflight read={read} />
        <B data-action="refresh" variant="outline" onClick={() => run("components/check")}>
          <RefreshCw size={15} />
          检查更新
        </B>
      </div>
      <div className="service-grid">
        {Object.entries(names).map(([k, title]) => {
          const Symbol = (
            {
              gateway: Layers,
              tailscale: NetworkIcon,
              mihomo: Globe,
              dns: Router,
              agent: Settings2,
              recovery: ShieldCheck,
            } as Record<string, typeof Layers>
          )[k];
          const update = v.updates?.[k];
          const authorized = k !== "tailscale" || v.meshUpdate;
          const latest = update?.Tag;
          const current = String(version(k) || "").replace(/^v/, "");
          const same = latest && latest.slice(1) === current;
          const available = update?.Available;
          const hasNew = !!available;
          const blocked = !authorized ? "未授权管理此安装方式" : "";
          const hint = hasNew ? blocked || "更新时服务会短暂重启" : "";
          const state = v.states?.[k === "gateway" ? "web" : k] || "未知";
          const missing = (k === "mihomo" || k === "tailscale") && !current && state !== "active";
          const standby = state === "inactive" && !missing && (
            (k === "mihomo" && !data.change?.proxy?.settings?.Enabled) ||
            (k === "dns" && !(data.change?.network?.settings?.Enabled && data.change?.network?.settings?.DNS))
          );
          return (
            <article key={k} className="service-tile" data-service={k}>
              <div className="service-identity">
                <span className="service-icon">
                  <Symbol size={23} strokeWidth={1.8} />
                </span>
                <div>
                  <h3>{title}</h3>
                  <div className="service-version">
                    {version(k) ||
                      (
                        {
                          dns: "本地解析",
                          agent: "网络配置",
                          recovery: "故障恢复",
                        } as Record<string, string>
                      )[k] ||
                      (missing ? "未安装" : "版本未知")}
                  </div>
                </div>
              </div>
              {update && (
                <div className="service-update">
                  <div>
                    <span title={"最近查询 " + dates(update.Checked)}>
                      {latest
                        ? same
                          ? "已是最新版"
                          : "稳定版 " + latest
                        : update.Checked
                          ? "查询失败"
                          : "等待查询"}
                    </span>
                    {(update.Result || hint) && (
                      <small>{update.Result || hint}</small>
                    )}
                  </div>
                  <button
                    type="button"
                    className="update-toggle"
                    role="switch"
                    aria-label={title + " 自动更新"}
                    aria-checked={update.Auto}
                    disabled={!admin || !!pending || !!installing}
                    onClick={() => toggleUpdate(k, !update.Auto)}
                  >
                    {pending === k ? "保存中" : "自动更新"}{" "}
                    <span aria-hidden="true" />
                  </button>
                </div>
              )}
              <div className="service-status">
                <Badge
                  tone={
                    state === "active"
                      ? "ok"
                      : state === "failed"
                        ? "danger"
                        : state === "inactive"
                          ? "neutral"
                          : "warning"
                  }
                >
                  {{
                    active: "运行中",
                    inactive: missing ? "未安装" : standby ? "未启用" : "未运行",
                    failed: "运行失败",
                    activating: "启动中",
                    deactivating: "停止中",
                    unknown: "未知",
                  }[String(state)] || state}
                </Badge>
                <div className="actions">
                  {admin && hasNew && (
                    <B
                      variant="outline"
                      className="install-now"
                      disabled={!!blocked || !!installing || !!pending}
                      title={
                        blocked || "安装 " + available + "，可能短暂中断服务"
                      }
                      onClick={() => installNow(k, available)}
                    >
                      {installing === k ? "更新中…" : "立即更新"}
                    </B>
                  )}
                  {admin && !missing && !standby && ["tailscale", "mihomo", "dns"].includes(k) && (
                    <B
                      variant="outline"
                      disabled={!!installing}
                      onClick={() => restart(k)}
                    >
                      重启
                    </B>
                  )}
                  {(update || v[k] || k === "gateway") && (
                    <B variant="outline" onClick={() => showInfo(k)}>
                      详情 <ChevronRight size={14} />
                    </B>
                  )}
                </div>
              </div>
            </article>
          );
        })}
      </div>
      {info && (
        <Editor title={names[info] + " · 版本详情"} close={() => showInfo("")}>
          <Line title="当前版本">{v[info] || "—"}</Line>
          <Line title="系统架构">{v.architecture || "—"}</Line>
          {v.updates?.[info] && (
            <>
              <Line title="官方稳定版">{v.updates[info].Tag || "—"}</Line>
              <Line title="最近查询">{dates(v.updates[info].Checked)}</Line>
              <Line title="自动更新">
                {v.updates[info].Auto ? "每天 04:00 · 官方稳定版" : "已关闭"}
              </Line>
            </>
          )}
        </Editor>
      )}
    </>
  );
}
function Logs({ data, run, read }: Props) {
  const [unit, selectUnit] = useState(""),
    [level, selectLevel] = useState(7),
    [start, changeStart] = useState(0);
  const events: D[] = (data.serviceLogs || [])
    .filter((r: D) => (!unit || r.unit === unit) && Number(r.priority) <= level)
    .reverse();
  const [filter, set] = useState(""),
    [offset, move] = useState(0),
    [entries, list] = useState<D[]>([]),
    [err, fail] = useState("");
  useEffect(() => {
    let live = true;
    fail("");
    read("logs?offset=" + offset + "&action=" + encodeURIComponent(filter))
      .then((r) => {
        if (live) list(r);
      })
      .catch((e) => fail(e.message));
    return () => {
      live = false;
    };
  }, [filter, offset, data.logs]);
  return (
    <>
      <Card
        title="操作审计"
        icon={ClipboardList}
        action={
          <div className="actions">
            <select
              aria-label="操作筛选"
              value={filter}
              onChange={(e) => {
                move(0);
                set(e.target.value);
              }}
            >
              <option value="">全部操作</option>
              {[
                "auth",
                "changes",
                "mesh",
                "proxy",
                "subscriptions",
                "users",
                "backups",
                "restore",
                "components",
                "system",
              ].map((k) => (
                <option key={k}>{k}</option>
              ))}
            </select>

            <B
              onClick={() =>
                run("diagnostics/export", {}, "POST", "diagnostics")
              }
            >
              <Download size={16} />
              导出诊断
            </B>
          </div>
        }
      >
        {err && <p role="alert">{err}</p>}
        {!err && !entries.length && <p>暂无操作记录</p>}
        <GridTable name="audit" headers="时间|用户|操作|返回码|结果">
          {entries.map((v, i) => (
            <tr key={i}>
              <td>{dates(v.time)}</td>
              <td>{v.user}</td>
              <td>{v.action}</td>
              <td>{v.result}</td>
              <td>
                <Badge
                  tone={
                    v.result >= 500
                      ? "danger"
                      : v.result >= 400
                        ? "warning"
                        : "ok"
                  }
                >
                  {v.result < 400
                    ? "成功"
                    : v.result === 403
                      ? "权限受限"
                      : v.result === 409
                        ? "配置冲突"
                        : v.result === 429
                          ? "请求频繁"
                          : v.result >= 500
                            ? "服务不可用"
                            : "请求未通过"}
                </Badge>
              </td>
            </tr>
          ))}
        </GridTable>
        <div className="log-pager">
          {" "}
          <B
            variant="outline"
            disabled={!offset}
            onClick={() => move(offset - 50)}
          >
            上一页
          </B>
          <span>{Math.floor(offset / 50) + 1}</span>
          <B
            variant="outline"
            disabled={entries.length < 50}
            onClick={() => move(offset + 50)}
          >
            下一页
          </B>
        </div>
      </Card>
      <Card
        title="服务事件"
        icon={Activity}
        action={
          <div className="actions">
            <select
              aria-label="服务筛选"
              value={unit}
              onChange={(e) => {
                selectUnit(e.target.value);
                changeStart(0);
              }}
            >
              <option value="">全部服务</option>
              {["web", "agent", "recovery", "mihomo", "dns", "tailscale"].map(
                (k) => (
                  <option key={k}>{k}</option>
                ),
              )}
            </select>
            <select
              aria-label="事件级别"
              value={level}
              onChange={(e) => {
                selectLevel(Number(e.target.value));
                changeStart(0);
              }}
            >
              <option value={7}>全部级别</option>
              <option value={4}>警告及以上</option>
              <option value={3}>错误及以上</option>
            </select>
          </div>
        }
      >
        <GridTable name="events" headers="时间|服务|级别|事件">
          {events.slice(start, start + 20).map((v, i) => (
            <tr key={i}>
              <td>{dates(Number(v.timestamp) / 1e6)}</td>
              <td>{v.unit}</td>
              <td>
                <Badge
                  tone={
                    Number(v.priority) <= 3
                      ? "danger"
                      : Number(v.priority) === 4
                        ? "warning"
                        : "neutral"
                  }
                >
                  {[
                    "紧急",
                    "警报",
                    "严重",
                    "错误",
                    "警告",
                    "通知",
                    "信息",
                    "调试",
                  ][Number(v.priority)] ?? v.priority}
                </Badge>
              </td>
              <td>
                {v.help ? (
                  <details>
                    <summary>{v.event}</summary>
                    <small>{v.help}</small>
                  </details>
                ) : (
                  v.event
                )}
              </td>
            </tr>
          ))}
        </GridTable>
        {!events.length && <p>暂无可读取的服务事件</p>}{" "}
        <div className="log-pager">
          {" "}
          <B
            variant="outline"
            disabled={!start}
            onClick={() => changeStart(start - 20)}
          >
            上一页
          </B>
          <span>{Math.floor(start / 20) + 1}</span>
          <B
            variant="outline"
            disabled={events.length <= start + 20}
            onClick={() => changeStart(start + 20)}
          >
            下一页
          </B>
        </div>
      </Card>
    </>
  );
}
function Environment({data,run,admin}:Pick<Props,"data"|"run"|"admin">) {
  const hw=data.hardware, dev=hw?.device;
  if (!dev) return null;
  const current=data.change?.performance || "auto";
  const model = /^(default string|system product name|to be filled by o\.e\.m\.|unknown|none)$/i.test(dev.Model || "")
    ? "" : dev.Model;
  return (
    <Card title="运行环境" icon={Cpu} art="silicon" action={admin && (
      <div className="mode-choice" role="group" aria-label="性能模式">
        {Object.entries({auto:"自动",light:"轻量",standard:"标准"}).map(([mode,label])=>(
          <button type="button" key={mode} aria-pressed={current===mode}
            onClick={()=>{if(current!==mode) run("changes/plan",{Settings:{Kind:"performance",Mode:mode}})}}>
            {label}
          </button>
        ))}
      </div>
    )}>
      <div className="actions">
        <strong>{dev.OneCloud ? "玩客云 S805" : model || data.hostname || location.hostname}</strong>
        <Badge>{data.change?.light?"轻量模式":"标准模式"}</Badge>
        <span>{dev.Arch} · {dev.MemoryMiB} MiB</span>
        <span>{dev.System} · {dev.Kernel}</span>
        <Badge tone={hw.tproxy && hw.routing ? "ok":"neutral"}>TProxy {hw.tproxy && hw.routing?"可用":"受限"}</Badge>
        <Badge tone={hw.tun ? "ok":"neutral"}>TUN {hw.tun?"可用":"受限"}</Badge>
      </div>
      <details><summary>模式说明</summary>
        <p className="hint">自动模式在玩客云或内存不超过 1 GiB 时启用轻量配置。轻量模式降低代理内存预算和并发，缩小 DNS 缓存，每 10 秒测速。切换时代理可能短暂重连。</p>
      </details>
    </Card>
  );
}

function System({ data, run, admin }: Props) {
  const [copyStatus, copy] = useState("");
  async function copyAddress() {
    try {
      await navigator.clipboard.writeText(location.origin);
      copy("已复制");
    } catch {
      copy("请手动复制");
    }
  }
  const [renaming, rename] = useState("");
  const [accessOpen, setAccessOpen] = useState(false);
  const [archive, store] = useState<D>(),
    [msg, error] = useState(""),
    [subs, set] = useState<string[]>();
  return (
    <>
      <Environment data={data} run={run} admin={admin} />
      <div className="pair">
        <Card title="账户与会话" icon={UsersRound}>
          <ul className="card-grid accounts">
            {data.users?.map((u: D) => (
              <InfoCard key={u.name} active={!u.disabled}>
                <span className="user-monogram" aria-hidden="true">
                  {u.name.slice(0, 1).toUpperCase()}
                </span>
                <h3>{u.name}</h3>
                <Badge
                  tone={
                    u.disabled
                      ? "warning"
                      : u.role === "admin"
                        ? "accent"
                        : "neutral"
                  }
                >
                  {u.disabled
                    ? "已禁用"
                    : u.role === "admin"
                      ? "管理员"
                      : "只读"}
                </Badge>
                <div className="actions">
                  <B type="button" data-action="edit" onClick={() => rename(u.name)}>修改用户名</B>
                  {u.role === "viewer" && (
                    <>
                    <B
                      variant="outline"
                      onClick={() =>
                        run(
                          "users",
                          { Username: u.name, Disabled: !u.disabled },
                          "PUT",
                        )
                      }
                    >
                      {u.disabled ? "启用" : "禁用"}
                    </B>
                    <B
                      variant="destructive"
                      onClick={() =>
                        confirm("删除此账户？") &&
                        run(
                          "users",
                          { Username: u.name, Confirm: "delete" },
                          "DELETE",
                        )
                      }
                    >
                      删除
                    </B>
                    </>
                  )}
                </div>
              </InfoCard>
            ))}
          </ul>
          {renaming && (
            <Editor title="修改用户名" close={() => rename("")}>
              <form onSubmit={submit(async v => {
                const result = await run("users/rename", {Username: renaming, Name: v.Name}, "PUT");
                if (!result) return;
                rename("");
                if (result.self) location.reload();
              })}>
                <label>新用户名
                  <input name="Name" required minLength={2} maxLength={32} autoComplete="off"
                    pattern="[a-zA-Z0-9_.\-]{2,32}" defaultValue={renaming} />
                </label>
                <small>2–32 位，可用字母、数字、点、下划线和短横线。密码保持不变，其他会话将退出。</small>
                <div className="edit-actions">
                  <B type="button" variant="outline" onClick={() => rename("")}>取消</B>
                  <B type="submit">保存</B>
                </div>
              </form>
            </Editor>
          )}
          <details>
            <summary>
              <UserPlus size={16} />
              添加只读账号
            </summary>
            <form
              className="inline-form"
              onSubmit={submit(async (v, f) => {
                if (await run("users", v)) {
                  f.reset();
                  f.closest("details")?.removeAttribute("open");
                }
              })}
            >
              <div className="fields">
                {field("用户名", "Username", "", "text", true)}
                {field(
                  "密码（至少 8 个字符）",
                  "Password",
                  "",
                  "password",
                  true,
                )}
              </div>
              <div className="edit-actions">
                <CancelDetails />
                <B>创建账户</B>
              </div>
            </form>
          </details>
          <details>
            <summary>
              <KeyRound size={16} />
              修改管理员密码
              <ChevronRight size={16} />
            </summary>
            <form
              className="inline-form"
              onSubmit={submit(async (v) => {
                if (await run("auth/password", v, "PUT")) location.reload();
              })}
            >
              <div className="fields">
                {field("当前密码", "Current", "", "password", true)}
                {field(
                  "新密码（至少 8 个字符）",
                  "Password",
                  "",
                  "password",
                  true,
                )}
              </div>
              <div className="edit-actions">
                <CancelDetails />
                <B>修改并重新登录</B>
              </div>
            </form>
          </details>
          <details>
            <summary>
              <Monitor size={16} />
              登录会话 · {data.sessions?.length || 0}
              <ChevronRight size={16} />
            </summary>
            <ul className="card-grid sessions">
              {data.sessions?.map((v: D) => (
                <InfoCard key={v.id}>
                  <h3>{v.user}</h3>
                  <small>{v.source}</small>
                  <div className="card-detail">
                    <small>到期 {dates(v.until)}</small>
                    {v.current ? (
                      <Badge tone="ok">当前会话</Badge>
                    ) : (
                      <B
                        variant="outline"
                        onClick={() =>
                          run("auth/sessions", { ID: v.id }, "DELETE")
                        }
                      >
                        撤销
                      </B>
                    )}
                  </div>
                </InfoCard>
              ))}
            </ul>
          </details>
        </Card>
        <Card
          title="管理入口与 HTTPS"
          icon={LockKeyhole}
          art={accessOpen ? undefined : "cluster"}
          action={
            <EditToggle
              label="管理入口"
              open={accessOpen}
              set={setAccessOpen}
            />
          }
        >
          <Line title="当前地址">
            <span>{location.origin}</span>
            <button
              type="button"
              aria-label="复制当前地址"
              onClick={copyAddress}
            >
              <Copy size={15} />
            </button>
            <small role="status">{copyStatus}</small>
          </Line>
          <Line title="附加 HTTPS 入口">
            {data.access?.active ? (
              <>
                {data.access.Address} <Badge tone="accent">已开启</Badge>
              </>
            ) : data.access?.configured ? (
              <Badge>配置存在，监听失败</Badge>
            ) : (
              <Badge tone="neutral">未开启</Badge>
            )}
          </Line>
          {data.access?.active && (
            <Line title="允许来源">
              {list(data.access.CIDR).map((c) => (
                <Badge key={c} tone="neutral">
                  {c}
                </Badge>
              ))}
            </Line>
          )}
          {accessOpen && location.protocol === "https:" && data.access?.active && (
            <form onSubmit={submit(async (v, f) => {
              if (await run("system/access", { Access: { Address: data.access.Address, CIDR: v.CIDR } }, "PUT")) {
                f.reset();
                setAccessOpen(false);
              }
            })}>
              <p>添加同一台设备的另一条连接地址，切换局域网和异地组网时仍可登录。已有来源会保留。</p>
              {field("新增允许访问的 IP", "CIDR", undefined, "text", true, "例如 100.64.0.9")}
              <div className="edit-footer">
                <div className="edit-actions">
                  <B type="button" variant="outline" onClick={() => setAccessOpen(false)}>取消</B>
                  <B>保存并生效</B>
                </div>
              </div>
            </form>
          )}
          <div hidden={!accessOpen || location.protocol === "https:"}>
            <p>请从本机回环入口配置，证书须包含监听 IP</p>
            <form
              onSubmit={submit(async (v, f) => {
                if (await run("system/access", { Access: v }, "PUT")) {
                  f.reset();
                  setAccessOpen(false);
                }
              })}
            >
              <div className="fields">
                {field(
                  "监听 IP 和端口",
                  "Address",
                  undefined,
                  "text",
                  true,
                  "192.168.1.2:56443",
                )}
                {field(
                  "允许的来源网段 CIDR",
                  "CIDR",
                  undefined,
                  "text",
                  true,
                  "192.168.1.8/32,100.64.0.9/32",
                )}
                <label>
                  证书链 PEM
                  <textarea name="Cert" required autoComplete="off" />
                </label>
                <label>
                  证书私钥 PEM
                  <textarea name="PrivateKey" required autoComplete="off" />
                </label>
              </div>
              <div className="edit-footer">
                <B
                  type="button"
                  variant="destructive"
                  onClick={async () => {
                    if (
                      confirm("关闭附加 HTTPS 入口并删除此处保存的证书？") &&
                      (await run("system/access", {}, "DELETE"))
                    )
                      setAccessOpen(false);
                  }}
                >
                  关闭附加入口
                </B>
                <div className="edit-actions">
                  <B type="button" variant="outline" onClick={e => { e.currentTarget.form?.reset(); setAccessOpen(false); }}>取消</B>
                  <B>校验证书并开启</B>
                </div>
              </div>
            </form>
          </div>
        </Card>
        {admin && (
          <SiteEditor
            save={(value) => run("system/site", { Site: value }, "PUT")}
          />
        )}
        <Card title="备份与维护" icon={DatabaseBackup}>
          <details>
            <summary>
              <Download size={16} />
              导出备份
              <ChevronRight size={16} />
            </summary>
            <p>默认脱敏，设置口令可加密备份节点与订阅</p>
            <form
              className="inline-form"
              onSubmit={submit(async (v, f) => {
                await run(
                  "backups",
                  { Passphrase: v.Passphrase, Encrypted: !!v.Passphrase },
                  "POST",
                  "gateway-backup",
                );
                f.reset();
              })}
            >
              {field(
                "备份口令（可选，至少 12 位）",
                "Passphrase",
                "",
                "password",
              )}
              <div className="edit-actions">
                <CancelDetails />
                <B>导出备份</B>
              </div>
            </form>
          </details>
          <details>
            <summary>
              <Upload size={16} />
              恢复备份
              <ChevronRight size={16} />
            </summary>
            <label>
              选择备份文件
              <input
                type="file"
                accept=".json"
                onChange={async (e) => {
                  store(undefined);
                  set(undefined);
                  error("");
                  try {
                    const f = e.target.files?.[0];
                    if (!f || f.size > 3 * 1024 * 1024) throw Error();
                    const x = JSON.parse(await f.text());
                    if (!x.Archive && !x.Backup) throw Error();
                    store(x);
                  } catch {
                    error("文件过大或格式错误");
                  }
                }}
              />
            </label>
            {msg && (
              <OperationDialog
                title="读取备份失败"
                failed
                close={() => error("")}
              >
                {msg}
              </OperationDialog>
            )}
            {archive && (
              <form
                onSubmit={submit(async (v) => {
                  const payload = archive.Archive
                    ? { Archive: archive.Archive }
                    : { Backup: archive.Backup, Checksum: archive.Checksum };
                  const res = await run("restore/plan", {
                    ...payload,
                    ...v,
                    Confirm:
                      subs && v.Section === "subscriptions"
                        ? "import" + archive.Archive.Checksum
                        : "",
                  });
                  set(res?.subscriptions);
                })}
              >
                <div className="fields">
                  <label>
                    按模块恢复
                    <select name="Section" onChange={() => set(undefined)}>
                      <option value="proxy">代理配置</option>
                      {archive.Archive && (
                        <>
                          <option value="network">设备与 DNS</option>
                          <option value="mesh">组网偏好</option>
                          <option value="subscriptions">
                            订阅（以停用状态导入）
                          </option>
                        </>
                      )}
                    </select>
                  </label>
                  {field("加密备份口令", "Passphrase", "", "password")}
                </div>
                <div className="edit-actions">
                <B type="button" variant="outline" onClick={e => {
                  const panel = e.currentTarget.closest("details");
                  e.currentTarget.form?.reset();
                  store(undefined); set(undefined); error(""); const input = panel?.querySelector<HTMLInputElement>("input[type=file]"); if (input) input.value = "";
                  panel?.removeAttribute("open");
                }}>取消</B>
                <B>{subs ? "确认导入" : "校验并预览恢复"}</B>
              </div>
              </form>
            )}
          </details>
          <details>
            <summary>
              <SquareTerminal size={16} />
              升级与卸载命令
              <ChevronRight size={16} />
            </summary>
            <p>
              版本升级前请从本机备份配置、核对发布包和旧版摘要。在解压目录运行以下脚本。
            </p>
            <code>sudo bash upgrade.sh 旧版.deb 旧版SHA256</code>
            <p>
              卸载前将客户端恢复为原网关，撤回组网发布并停用设备策略。以下命令保留配置。
            </p>
            <code>sudo bash uninstall.sh --keep</code>
          </details>
          <details>
            <summary>
              <ShieldAlert size={16} />
              安全模式
              <ChevronRight size={16} />
            </summary>
            <p>
              先将终端切回原网关。此操作停用旁路、专用 DNS
              和代理，保留组网及管理服务。
            </p>
            <B
              variant="destructive"
              onClick={() =>
                confirm("立即进入安全模式？") &&
                run("system/safe-mode", { Confirm: "safe-mode" })
              }
            >
              进入安全模式
            </B>
          </details>
        </Card>
      </div>
    </>
  );
}
export function Controls(p: Props) {
  if (p.page === 4)
    return (
      <>
        <Subs {...p} />
        <Nodes {...p} />
      </>
    );
  const Page = [Network, Network, Components, Logs, System][p.page - 5];
  return <Page {...p} />;
}
