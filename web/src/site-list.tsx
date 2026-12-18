import { Badge } from "./status";
import { useEffect, useRef, useState } from "react";
import { Search, Undo2 } from "lucide-react";
import { Button } from "./button";
import catalog from "../../internal/core/ai_sites.json";

type Data = Record<string, any>;
type ListName = "ProxySites" | "DirectSites";
export type SiteDrafts = Partial<
  Record<ListName, { original: string; text: string; pending?: string }>
>;
export function countSites(lines: string[] | null = []) {
  return (lines || []).filter((x) => x.trim() && !x.trimStart().startsWith("#"))
    .length;
}
export function SiteList({
  direct,
  proxy,
  change,
  drafts,
  plan,
  review,
}: {
  direct: boolean;
  proxy: Data;
  change: Data;
  drafts: SiteDrafts;
  plan: (settings: Data) => Promise<any>;
  review: boolean;
}) {
  const key = direct ? "DirectSites" : "ProxySites";
  const name = direct ? "直连站点" : "代理站点";
  const r = proxy.settings?.Routing || {};
  const companies = catalog.filter((c) => c.direct === direct);
  function customRoute(host: string) {
    const match = (site: string) => site && ("." + host).endsWith("." + site);
    if (r.DirectSites?.some(match)) return "自定义直连";
    if (r.ProxySites?.some(match)) return "自定义代理";
    return "";
  }
  const original: string = (r[key] || []).join("\n");
  const editor = useRef<HTMLTextAreaElement>(null);
  const [query, search] = useState("");
  const [missing, miss] = useState(false);
  const [draft, set] = useState(drafts[key]);
  const text = draft?.text ?? original;
  const dirty = text !== original;
  const conflict = dirty && draft?.original !== original;
  const lines = text.split(/\r?\n/);
  const count = countSites(lines);
  const headings = lines.flatMap((x, i) =>
    x.trimStart().startsWith("#")
      ? [{ title: x.trim().slice(1).trim(), i }]
      : [],
  );
  const other = (r[direct ? "ProxySites" : "DirectSites"] || []) as string[];
  const total = count + countSites(other);
  const tooMany = headings.length + other.length - countSites(other) > 128;
  const allowed =
    proxy.settings?.Enabled &&
    proxy.settings?.Mode === "rule" &&
    proxy.items?.some((n: Data) => n.Type === "vless" && n.UDP);
  function reset() {
    delete drafts[key];
    set(undefined);
    miss(false);
  }
  useEffect(() => {
    if (
      draft?.pending &&
      draft.pending === change.id &&
      change.status === "committed"
    )
      reset();
  }, [change.id, change.status, draft?.pending]);
  function find() {
    const field = editor.current;
    if (!field || !query.trim()) return;
    const needle = query.trim().toLowerCase();
    const value = text.toLowerCase();
    let at = value.indexOf(needle, field.selectionEnd);
    if (at < 0) at = value.indexOf(needle);
    miss(at < 0);
    if (at < 0) return;
    field.focus();
    field.setSelectionRange(at, at + needle.length);
    const line = text.slice(0, at).split("\n").length - 1;
    field.scrollTop = Math.max(
      0,
      line * parseFloat(getComputedStyle(field).lineHeight) -
        field.clientHeight / 2,
    );
  }
  async function save() {
    if (!allowed || !dirty || conflict) return;
    const saved = await plan({
      Kind: "proxy",
      Edit: "routing",
      Routing: {
        ...r,
        [key]: lines.filter((s) => s.trim()),
      },
    });
    if (saved?.status === "committed") reset();
    else if (saved?.id && draft) {
      const next = { ...draft, pending: saved.id };
      drafts[key] = next;
      set(next);
    }
  }
  return (
    <section className="panel site-list">
      <details className="ai-catalog">
        <summary>内置 AI · {companies.length} 家 · 默认{direct ? "直连" : "代理"}</summary>
        <p>智能分流时匹配以下域名及子域名。要更改走向，请在自定义列表中添加域名并保存。共享登录和静态资源也会按域名分流。</p>
        {companies.map((c) => (
          <details key={c.company}>
            <summary>{c.company} · {c.platform}（{c.domains.length}）</summary>
            <ul>
              {c.domains.map((host) => (
                <li key={host}>{host} <small>{customRoute(host)}</small></li>
              ))}
            </ul>
          </details>
        ))}
      </details>
      <div className="list-toolbar">
        <strong>自定义 {count} 条</strong>
        {headings.length > 0 && (
          <select
            style={{ width: "auto", maxWidth: "12em" }}
            aria-label="跳转分类"
            value=""
            onChange={(e) => {
              const i = Number(e.target.value),
                field = editor.current;
              if (!field || !e.target.value) return;
              const start = lines
                .slice(0, i)
                .reduce((n, x) => n + x.length + 1, 0);
              field.focus();
              field.setSelectionRange(start, start + lines[i].length);
              field.scrollTop =
                i * parseFloat(getComputedStyle(field).lineHeight);
            }}
          >
            <option disabled value="">
              跳转分类
            </option>
            {headings.map((h) => (
              <option key={h.i} value={h.i}>
                {h.title}
              </option>
            ))}
          </select>
        )}
        <div className="list-search">
          <Search size={15} />
          <input
            type="search"
            aria-label="查找站点"
            placeholder="查找站点"
            value={query}
            onChange={(e) => {
              search(e.target.value);
              miss(false);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") find();
            }}
          />
          <button type="button" disabled={!query.trim()} onClick={find}>
            下一处
          </button>
        </div>
        {missing && <small role="status">未找到</small>}
      </div>
      {!allowed && (
        <p className="alert">请启用规则模式和支持 UDP 的 VLESS 节点</p>
      )}
      {conflict && (
        <p role="alert" className="alert">
          此列表已在其他会话更新，请先复制草稿，再点「取消」载入最新列表。
        </p>
      )}
      <textarea
        ref={editor}
        className="site-lines"
        aria-label={name + "列表"}
        spellCheck={false}
        wrap="off"
        autoCapitalize="off"
        placeholder={
          "每行一个域名、网址、IP 或网段\n#示例\nexample.com\nhttps://www.example.org\n203.0.113.0/24"
        }
        value={text}
        onChange={(e) => {
          const value = e.target.value;
          if (value === original) {
            reset();
            return;
          }
          const next = { original: draft?.original ?? original, text: value };
          drafts[key] = next;
          set(next);
          miss(false);
        }}
      />
      <div className="list-foot">
        <span className="status-row">
          {dirty && <Badge tone="warning">未保存</Badge>}每行一条，#标题
          分组，直连优先
        </span>
        <span className={tooMany || total > 2048 ? "error" : ""}>
          {tooMany ? "分类最多 128 个" : `两份列表合计 ${total} / 2048`}
        </span>
      </div>
      <div className="edit-actions">
        <Button
          type="button"
          variant="outline"
          disabled={!dirty}
          onClick={reset}
        >
          <Undo2 size={14} />
          取消
        </Button>
        <Button
          type="button"
          disabled={!allowed || !dirty || conflict || tooMany || total > 2048}
          onClick={save}
        >
          {review ? "预览变更" : "保存"}
        </Button>
      </div>
    </section>
  );
}
