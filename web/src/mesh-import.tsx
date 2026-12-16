import { OperationDialog } from "./operation-result";
import { useRef, useState, type RefObject } from "react";
import { ClipboardPaste, ShieldCheck } from "lucide-react";
import { Button as B } from "./button";
import { Dialog } from "./dialog";
import { enrollment, type MeshDraft } from "./enrollment";

type Parsed = ReturnType<typeof enrollment>;
export function MeshImport({
  target,
  onPolicy,
  disabled,
}: {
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
      {opened && <ImportCommand close={() => open(false)} apply={apply} />}
    </>
  );
}

function ImportCommand({
  close,
  apply,
}: {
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
      if (result.skipped.length) show(result);
      else apply(result);
    } catch (e) {
      fail(e instanceof Error ? e.message : "无法解析，请核对命令");
      el.focus();
      el.select();
    }
  }
  return (
    <Dialog title="560-Mesh 一键导入" kind="mesh-import" close={close}>
      {review ? (
        <>
          <p>以下选项由客户端管理，将跳过这些设置。</p>
          <div className="hint">{review.skipped.join("、")}</div>
          <p>导入后点击保存并连接，路由在「子网与出口」保存</p>
          <div className="dialog-actions">
            <B variant="outline" onClick={close}>
              取消
            </B>
            <B onClick={() => apply(review)}>导入其余设置</B>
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
          <p>从 560-Mesh「设备接入」复制命令</p>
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
            本地解析，不自动连接或发布路由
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
