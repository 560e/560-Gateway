import {
  LayoutDashboard,
  Network,
  Globe2,
  Router,
  Layers,
  Box,
  ScrollText,
  Settings2,
} from "lucide-react";

// Page numbers also select the data sources, editors and help topics.
export const pages = [
  { title: "运行概览", href: "#overview" },
  { title: "异地组网", href: "#mesh" },
  { title: "运行状态", href: "#proxy" },
  { title: "订阅管理", href: "#subscriptions" },
  { title: "节点管理", href: "#nodes" },
  { title: "本地网络", href: "#devices" },
  { title: "网络设置", href: "#network" },
  { title: "服务组件", href: "#services" },
  { title: "日志诊断", href: "#logs" },
  { title: "系统设置", href: "#settings" },
  { title: "代理站点", href: "#proxy-sites" },
  { title: "直连站点", href: "#direct-sites" },
];

export const sections = [
  { group: "运行监控", title: "运行概览", icon: LayoutDashboard, children: [0] },
  { group: "网络服务", title: "异地组网", icon: Network, children: [1] },
  { group: "网络服务", title: "代理总览", icon: Globe2, children: [2, 10, 11] },
  { group: "网络服务", title: "节点管理", icon: Layers, children: [4] },
  { group: "网络服务", title: "本地网络", icon: Router, children: [5] },
  { group: "系统管理", title: "服务组件", icon: Box, children: [7] },
  { group: "系统管理", title: "日志诊断", icon: ScrollText, children: [8] },
  { group: "系统管理", title: "系统设置", icon: Settings2, children: [9] },
];

export function currentPage() {
  if (location.hash === "#subscriptions") return 4;
  if (location.hash === "#network") return 5; // 兼容原网络设置链接
  return Math.max(
    0,
    pages.findIndex((p) => p.href === location.hash),
  );
}
