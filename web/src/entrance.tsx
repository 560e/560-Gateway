import { useState, type FormEvent, type ReactNode } from "react";
import {
  ArrowRight,
  Eye,
  EyeOff,
  KeyRound,
  LoaderCircle,
  LockKeyhole,
  ShieldCheck,
  User,
} from "lucide-react";
import { Button } from "./button";
import { Copyright, useSite } from "./site";
import "./entrance.css";

// The traces and LEDs use the same coordinate space as the hardware artwork.
export function GatewayArt() {
  return (
    <svg className="gateway-art" viewBox="0 0 1536 1024" aria-hidden="true">
      <g fill="none" stroke="white" strokeWidth="6" strokeLinecap="round">
        <path pathLength="100" d="M0 195L282 331" />
        <path pathLength="100" d="M1536 281L1307 331L1304 339L1232 353" />
        <path pathLength="100" d="M0 486L180 450L214 456L271 490" />
        <path pathLength="100" d="M1317 550L1387 533L1424 493L1536 466" />
        <path pathLength="100" d="M495 718L410 740L364 785L0 884" />
        <path pathLength="100" d="M920 701L1055 777L1056 824L1396 1024" />
        <path pathLength="100" d="M1536 916L1334 806L1199 785L1010 683" />
        <path pathLength="100" d="M0 772L264 706L300 673L399 649" />
      </g>
      <g fill="white">
        <circle cx="1158" cy="592" r="7" />
        <circle cx="1193" cy="584" r="7" />
        <circle cx="1227" cy="576" r="7" />
      </g>
    </svg>
  );
}

const credentials = {
  Username: { Icon: User, label: "用户名" },
  Password: { Icon: LockKeyhole, label: "密码" },
  Token: { Icon: KeyRound, label: "初始化令牌" },
};

function Credential({
  name,
  placeholder,
  autoComplete,
  initial = "",
}: {
  name: keyof typeof credentials;
  placeholder: string;
  autoComplete: string;
  initial?: string;
}) {
  const { Icon, label } = credentials[name];
  const [visible, setVisible] = useState(false);
  const id = "gateway-" + name;
  return (
    <div className="credential">
      <label htmlFor={id}>
        <Icon size={20} aria-hidden="true" />
        {label}
      </label>
      <input
        id={id}
        name={name}
        defaultValue={initial}
        type={name === "Username" || visible ? "text" : "password"}
        placeholder={placeholder}
        autoComplete={autoComplete}
        autoCapitalize="none"
        spellCheck={false}
        required
      />
      {name === "Password" && (
        <button
          type="button"
          aria-label={visible ? "隐藏密码" : "显示密码"}
          onClick={() => setVisible(!visible)}
        >
          {visible ? <EyeOff size={19} /> : <Eye size={19} />}
        </button>
      )}
    </div>
  );
}

export function Entrance({
  initialized,
  authenticate,
  children,
}: {
  initialized: boolean;
  authenticate: (data: Record<string, FormDataEntryValue>, setup:boolean) => Promise<boolean>;
  children: ReactNode;
}) {
  const { site } = useSite();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [change, setChange] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setError("");
    setBusy(true);
    try {
      const data = Object.fromEntries(new FormData(event.currentTarget));
      if (await authenticate(data,change)) setChange(true);
    } catch (err) {
      setError(err instanceof Error ? err.message : "请求失败，请重试");
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="entrance">
      <section>
        {children}
        <div className="gateway-copy">
          <h1>
            {site.headline.endsWith("互联") ? (
              <>
                {site.headline.slice(0, -2)}
                <span>互联</span>
              </>
            ) : (
              site.headline
            )}
          </h1>
          {site.description && <p>{site.description}</p>}
        </div>
        <GatewayArt />
        <small>
          <Copyright />
        </small>
      </section>
      <main>
        <form key={String(change)} onSubmit={submit} aria-busy={busy}>
          <h1>
            <ShieldCheck aria-hidden="true" />
            {change ? "设置新的管理员密码" : "登录控制台"}
          </h1>
          <p>
            {initialized ? site.loginHint : change ? "验证设备后才能进入控制台，可同时修改用户名" : "首次登录使用 admin / admin，登录后须设置新密码"}
          </p>
          {change && (
            <>
              <Credential
                name="Token"
                placeholder="输入一次性令牌"
                autoComplete="off"
              />
              <small>在玩客云 SSH 终端执行以下命令查看令牌，有效期 15 分钟</small>
              <code>sudo 560 14</code>
            </>
          )}
          <Credential
            name="Username"
            initial={initialized ? "" : "admin"}
            placeholder="请输入用户名"
            autoComplete="username"
          />
          <Credential
            name="Password"
            placeholder={change ? "新密码至少 8 个字符" : "请输入密码"}
            autoComplete={change ? "new-password" : "current-password"}
          />
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
          <Button type="submit" disabled={busy}>
            {busy ? "验证中…" : change ? "保存并进入控制台" : "登录"}
            {busy ? <LoaderCircle size={19} /> : <ArrowRight size={19} />}
          </Button>
        </form>
      </main>
    </div>
  );
}
