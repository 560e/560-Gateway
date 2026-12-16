import type { ReactNode } from "react";
import { Dialog } from "./dialog";
import { Button } from "./button";

export function OperationDialog({
  title,
  children,
  close,
  wide = false,
  failed = false,
}: {
  title: string;
  children: ReactNode;
  close: () => void;
  wide?: boolean;
  failed?: boolean;
}) {
  return (
    <Dialog
      title={title}
      kind={wide ? "operation-result wide" : "operation-result"}
      close={close}
    >
      <div
        className="operation-body"
        data-failed={failed}
        tabIndex={wide ? 0 : undefined}
      >
        {children}
      </div>
      <div className="dialog-actions">
        <Button data-initial-focus type="button" onClick={close}>
          关闭
        </Button>
      </div>
    </Dialog>
  );
}
