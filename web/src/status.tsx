import type { ComponentProps, ReactNode } from "react";

type Tone = "ok" | "warning" | "danger" | "neutral" | "accent";
function stateTone(value: ReactNode): Tone {
  if (typeof value !== "string") return "neutral";
  if (/故障|失败|异常|阻断|过期|错误/.test(value)) return "danger";
  if (/待|未知|未|不可|暂停|需|离线|已停用|已禁用|已降级/.test(value))
    return "warning";
  if (
    /已检测|已通告|已匹配|已批准|已成为主路由|已下发|已连接|在线|已运行|运行中|启用|开启|分流中|代理中|正常|成功|已通过/.test(
      value,
    )
  )
    return "ok";
  return "neutral";
}
export function Badge({
  children,
  tone = stateTone(children),
}: {
  children: ReactNode;
  tone?: Tone;
}) {
  return (
    <span className="status-badge" data-tone={tone}>
      {children}
    </span>
  );
}
export function SwitchRow({
  label,
  ...input
}: Omit<ComponentProps<"input">, "type"> & { label: string }) {
  return (
    <label className="switch-row">
      <span>{label}</span>
      <input type="checkbox" {...input} />
    </label>
  );
}

export function meshState(value?: string) {
  const states: Record<string, string> = {
    Running: "已连接",
    Stopped: "已停止",
    NeedsLogin: "待登录",
    NoState: "未就绪",
    NeedsMachineAuth: "待审批",
    Starting: "连接中",
    InUseOtherUser: "其他用户正在使用",
  };
  return value ? (states[value] ?? value) : "不可用";
}
