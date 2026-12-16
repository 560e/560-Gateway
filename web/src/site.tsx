import { Badge } from "./status";
import { EditToggle } from "./page-tools";
import {
  createContext,
  useContext,
  useLayoutEffect,
  useState,
  type ReactNode,
} from "react";
import { Check, RotateCcw, PanelsTopLeft } from "lucide-react";
import { Button } from "./button";
export type Site = {
  name: string;
  headline: string;
  description: string;
  loginHint: string;
  copyright: string;
  filing: string;
  color: string;
  revision: number;
};
type State = { site: Site; defaults: Site; update: (s: Site) => void };
const Branding = createContext<State | null>(null);
export function useSite() {
  return useContext(Branding)!;
}
function ink(color: string) {
  const rgb = [1, 3, 5].map((i) => parseInt(color.slice(i, i + 2), 16));
  const light = (c: number) =>
    c <= 10 ? c / 3294.6 : ((c / 255 + 0.055) / 1.055) ** 2.4;
  while (
    0.2126 * light(rgb[0]) + 0.7152 * light(rgb[1]) + 0.0722 * light(rgb[2]) >
    0.183
  ) {
    for (let i = 0; i < 3; i++) rgb[i] = Math.floor(rgb[i] * 0.96);
  }
  return "#" + rgb.map((c) => c.toString(16).padStart(2, "0")).join("");
}
export function SiteProvider({
  state,
  children,
}: {
  state: State;
  children: ReactNode;
}) {
  const { site, defaults } = state;
  useLayoutEffect(() => {
    document.title = site.name;
    const root = document.documentElement;
    root.style.setProperty("--primary", ink(site.color));
    root.toggleAttribute("data-custom-color", site.color !== defaults.color);
  }, [site, defaults]);
  return <Branding.Provider value={state}>{children}</Branding.Provider>;
}
export function Copyright({ full = false }: { full?: boolean }) {
  const { site } = useSite();
  return (
    <>
      {full && site.name + "　"}
      {site.copyright}
      {site.filing && <span className="filing">{site.filing}</span>}
    </>
  );
}
const colors = [
  ["电光蓝", "#0857ef"],
  ["松石青", "#087c74"],
  ["科技蓝", "#215fe5"],
  ["海蓝", "#036ca9"],
  ["藏蓝", "#183f78"],
  ["石墨", "#364459"],
  ["琥珀", "#a7540a"],
  ["朱红", "#bb3931"],
];
const inputs = [
  ["name", "站点名称", 32, true],
  ["headline", "登录页主标题", 48, true],
  ["description", "站点简介", 120, false],
  ["loginHint", "登录提示", 100, false],
  ["copyright", "版权信息", 96, true],
  ["filing", "备案信息", 64, false],
] as const;
export function SiteEditor({
  save,
}: {
  save: (s: Site) => Promise<Site | undefined>;
}) {
  const { site, defaults, update } = useSite();
  const [editing, edit] = useState(false);
  const [draft, set] = useState(site);
  const dirty =
    inputs.some(([key]) => draft[key] !== site[key]) ||
    draft.color !== site.color;
  const tone = ink(draft.color);
  return (
    <section className="panel site-panel">
      <h2>
        <PanelsTopLeft size={20} />
        站点信息
        <EditToggle label="站点信息" open={editing} set={edit} />
      </h2>
      {!editing && (
        <>
          <div className="line">
            <span>站点名称</span>
            <strong>{site.name}</strong>
          </div>
          <div className="line">
            <span>主题色</span>
            <strong className="current-color">
              <i style={{ backgroundColor: site.color }} />
              {site.color.toUpperCase()}
            </strong>
          </div>
          <div className="line">
            <span>版权信息</span>
            <strong>{site.copyright || "—"}</strong>
          </div>
          {dirty && <Badge tone="warning">未保存</Badge>}
        </>
      )}
      <div hidden={!editing}>
        <p>登录前公开显示，请勿填写密钥或内网地址</p>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            if (!dirty) return;
            const result = await save(draft);
            if (result) {
              update(result);
              set(result);
              edit(false);
            }
          }}
        >
          <div className="site-fields">
            <div className="fields">
              {inputs.map(([key, label, length, required]) => (
                <label key={key}>
                  {label}
                  <input
                    name={"site-" + key}
                    maxLength={length}
                    required={required}
                    placeholder={required ? undefined : "可留空"}
                    value={draft[key]}
                    onChange={(e) => set({ ...draft, [key]: e.target.value })}
                  />
                </label>
              ))}
            </div>
            <fieldset className="swatches">
              <legend>站点主题色</legend>
              {colors.map(([name, color]) => (
                <button
                  type="button"
                  key={color}
                  title={name}
                  aria-label={name}
                  aria-pressed={draft.color === color}
                  style={{ backgroundColor: color }}
                  onClick={() => set({ ...draft, color })}
                >
                  {draft.color === color && <Check size={16} />}
                </button>
              ))}
              <label>
                <input
                  aria-label="自定义主题色"
                  type="color"
                  value={draft.color}
                  onChange={(e) => set({ ...draft, color: e.target.value })}
                />
                自定义
              </label>
              <span>{draft.color.toUpperCase()}</span>
            </fieldset>
            {tone !== draft.color && (
              <small>为确保白字清晰，主按钮将使用 {tone.toUpperCase()}。</small>
            )}
          </div>
          <div
            className="site-sample"
            style={{ backgroundColor: tone }}
            aria-label="站点外观预览"
          >
            <strong>{draft.name}</strong>
            <span>{draft.headline}</span>
            {draft.description && <span>{draft.description}</span>}
            {draft.loginHint && <span>{draft.loginHint}</span>}
            <small>
              {draft.copyright} {draft.filing}
            </small>
          </div>
          <div className="edit-footer">
            <Button
              type="button"
              variant="outline"
              onClick={() => set({ ...defaults, revision: site.revision })}
            >
              <RotateCcw size={16} />
              恢复站点默认值
            </Button>
            <div className="edit-actions">
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  set(site);
                  edit(false);
                }}
              >
                取消
              </Button>
              <Button disabled={!dirty}>保存站点设置</Button>
            </div>
          </div>
        </form>
      </div>
    </section>
  );
}
