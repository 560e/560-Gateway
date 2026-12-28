import { OperationDialog } from "./operation-result";
import { useRef, useState, type RefObject } from "react";
import { ClipboardPaste, ShieldCheck } from "lucide-react";
import { Button as B } from "./button";
import { Dialog } from "./dialog";
import { enrollment, type MeshDraft } from "./enrollment";

export type Parsed = ReturnType<typeof enrollment>;
type Approval = {
  connect?: (result: Parsed) => void;
  authorized?: string;
  pinned?: boolean;
  running?: boolean;
};
export function MeshImport({
  target,
  onPolicy,
  disabled,
  ...approval
}: Approval & {
  target: RefObject<HTMLFormElement | null>;
  onPolicy: (
    value: MeshDraft | null,
    mode: "reset" | "routes" | "replace",
  ) => void;
  disabled: boolean;
}) {
  const [opened, open] = useState(false);
  const [imported, setImported] = useState(false);
  const [note, setNote] = useState("");
  function apply({ connection, policy, skipped }: Parsed) {
    if (!target.current) return;
    if (connection) {
      for (const [name, value] of Object.entries(connection)) {
        const el = target.current.elements.namedItem(name) as HTMLInputElement;
        if (typeof value === "boolean") el.checked = value;
        else el.value = value;
      }
    }
    const hasPolicy = Object.keys(policy).length > 0;
    onPolicy(hasPolicy ? policy : null, connection ? "replace" : "routes");
    setImported(true);
    setNote(
      (connection ? "接入信息" : "") +
        (connection && hasPolicy ? "和" : "") +
        (hasPolicy ? "网络选项" : "") +
        "已填入，请核对后保存配置。" +
        (skipped.length ? "已跳过" + skipped.join("、") + "。" : ""),
    );
    open(false);
  }
  return (
    <>
      <div className="import-tools">
        {imported && (
          <button
            className="link-action"
            disabled={disabled}
            type="button"
            onClick={() => {
              target.current?.reset();
              onPolicy(null, "reset");
              setImported(false);
            }}
          >
            清空导入
          </button>
        )}
        <B
          type="button"
          aria-haspopup="dialog"
          disabled={disabled}
          onClick={() => open(true)}
        >
          <ClipboardPaste size={16} />
          一键导入
        </B>
      </div>
      {note && (
        <OperationDialog title="导入结果" close={() => setNote("")}>
          <span className="import-result">{note}</span>
        </OperationDialog>
      )}
      {opened && (
        <ImportCommand close={() => open(false)} apply={apply} {...approval} />
      )}
    </>
  );
}

function ImportCommand({
  close,
  apply,
  connect,
  authorized,
  pinned,
  running,
}: Approval & {
  close: () => void;
  apply: (result: Parsed) => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const [error, fail] = useState("");
  const [waiting, wait] = useState(false);
  const [review, show] = useState<Parsed>();
  async function parse(fromClipboard = false) {
    const el = input.current;
    if (!el || waiting) return;
    fail("");
    let source = el.value;
    if (fromClipboard || !source.trim()) {
      wait(true);
      try {
        source = await navigator.clipboard.readText();
      } catch {
        fail("无法读取剪贴板，请直接粘贴接入命令。");
        el.focus();
        return;
      } finally {
        wait(false);
      }
    }
    if (input.current !== el) return;
    try {
      const result = enrollment(source);
      el.value = "";
      if (result.skipped.length || (result.connection && connect)) show(result);
      else apply(result);
    } catch (e) {
      fail(e instanceof Error ? e.message : "无法解析，请核对命令");
      el.focus();
      el.select();
    }
  }
  const target = review?.connection;
  const blocked = pinned && target?.Server !== authorized;
  const needsApproval = target?.Server && target.Server !== authorized;
  return (
    <Dialog title="560-Mesh 一键导入" kind="mesh-import" close={close}>
      {review ? (
        <>
          {target && connect && (
            <>
              <p>请核对接收预授权密钥的控制面</p>
              <strong style={{ overflowWrap: "anywhere" }}>
                {target.Server || "官方 Tailscale"}
              </strong>
              {target.Hostname && <p>设备名称　{target.Hostname}</p>}
              {target.Tags && <p>节点标签　{target.Tags}</p>}
              {blocked ? (
                <p className="error" role="alert">
                  设备已锁定其他控制面，请核对接入命令。
                </p>
              ) : (
                <p>
                  确认后保存接入信息并连接。
                  {needsApproval && "以后连接此地址无需重复授权。"}
                </p>
              )}
              {(running || target.Force) && (
                <p>
                  此次操作可能中断现有组网连接。
                  {target.Force && "将强制重新认证。"}
                </p>
              )}
            </>
          )}
          {review.skipped.length > 0 && (
            <div className="hint">将跳过{review.skipped.join("、")}</div>
          )}
          {Object.keys(review.policy).length > 0 && (
            <p>路由和 DNS 选项仅填入草稿，请在「子网与出口」单独保存。</p>
          )}
          <div className="dialog-actions">
            <B variant="outline" onClick={close}>
              取消
            </B>
            {connect && target ? (
              <>
                <B variant="outline" onClick={() => apply(review)}>
                  仅填入
                </B>
                <B
                  disabled={blocked}
                  onClick={() => {
                    close();
                    connect(review);
                  }}
                >
                  {needsApproval ? "授权并连接" : "保存并连接"}
                </B>
              </>
            ) : (
              <B onClick={() => apply(review)}>导入其余设置</B>
            )}
          </div>
        </>
      ) : (
        <form
          autoComplete="off"
          onSubmit={(e) => {
            e.preventDefault();
            void parse();
          }}
        >
          <p>粘贴 560-Mesh 或 Tailscale 接入命令</p>
          <label>
            设备接入命令
            <input
              ref={input}
              type="password"
              readOnly={waiting}
              autoComplete="new-password"
              maxLength={8192}
              data-initial-focus
              placeholder="tailscale up … 或 tailscale set …"
              onChange={() => fail("")}
            />
          </label>
          {error && (
            <p role="alert" className="error">
              {error}
            </p>
          )}
          <div className="hint">
            <ShieldCheck size={18} />
            在浏览器中解析，确认前不会发送密钥
          </div>
          <div className="dialog-actions">
            <button
              type="button"
              className="link-action"
              disabled={waiting}
              onClick={() => parse(true)}
            >
              <ClipboardPaste size={16} />
              从剪贴板导入
            </button>
            <B type="button" variant="outline" onClick={close}>
              取消
            </B>
            <B disabled={waiting} type="submit">
              {waiting ? "正在读取…" : "导入配置"}
            </B>
          </div>
        </form>
      )}
    </Dialog>
  );
}
