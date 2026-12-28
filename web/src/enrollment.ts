// Parse 560-Mesh buildEnrollmentCommand output as data. Never pass a command to a shell.
export type MeshDraft = {
  Routes?: string[];
  Exit?: boolean;
  AcceptDNS?: boolean;
  AcceptRoutes?: boolean;
};
const extra: Record<string, string> = {
  "exit-node": "使用其他出口节点",
  "exit-node-allow-lan-access": "通过出口访问本地网络",
  ssh: "Tailscale SSH",
  "shields-up": "阻止入站",
  unattended: "无人值守",
  reset: "重置客户端偏好",
};
const textFlags = [
  "auth-key",
  "login-server",
  "hostname",
  "advertise-routes",
  "advertise-tags",
  "exit-node",
];
const boolFlags = [
  "accept-dns",
  "accept-routes",
  "advertise-exit-node",
  "force-reauth",
  ...Object.keys(extra).filter((k) => k !== "exit-node"),
];
export function enrollment(source: string) {
  const input = source.trim().replace(/\\\r?\n/g, " ");
  if (input.length > 8192 || /[\r\n;&|<>$\x60]/.test(input))
    throw Error("请只粘贴一条 560-Mesh 接入命令");
  const args = input.split(/[ \t]+/);
  if (args[0] === "sudo") args.shift();
  if (!/^tailscale(?:\.exe)?$/i.test(args.shift() || ""))
    throw Error("请从 560-Mesh 的设备接入页复制完整命令");
  const mode = args.shift();
  if (mode !== "up" && mode !== "set")
    throw Error("仅支持加入命令和子网发布命令");
  const flags = new Map<string, string>();
  while (args.length) {
    const m = /^--([a-z-]+)(?:=(.*))?$/.exec(args.shift()!);
    if (!m) throw Error("命令中存在多余内容");
    const k = m[1] === "authkey" ? "auth-key" : m[1];
    if (flags.has(k)) throw Error("命令中有重复参数");
    if (mode === "set" && k !== "advertise-routes")
      throw Error("仅支持单独发布子网的 set 命令");
    let v = m[2];
    if (textFlags.includes(k)) {
      v = v ?? args.shift() ?? "";
      if (!v || v.startsWith("--")) throw Error("缺少参数值");
      v = v.replace(/^"([^"]+)"$/, "$1");
    } else if (boolFlags.includes(k)) {
      v = v ?? "true";
      if (!["true", "false"].includes(v)) throw Error("开关参数格式有误");
    } else throw Error("发现无法识别的选项，请从设备接入页重新复制");
    flags.set(k, v);
  }
  const get = (k: string) => flags.get(k) ?? "";
  const routes = flags.has("advertise-routes")
    ? get("advertise-routes").split(",")
    : [];
  const policy: MeshDraft = {};
  if (
    routes.length > 16 ||
    routes.some((route) => {
      const parts = route.split("/");
      const oct = parts[0].split(".");
      if (
        parts.length !== 2 ||
        oct.length !== 4 ||
        oct.some((n) => !/^(0|[1-9]\d{0,2})$/.test(n) || +n > 255) ||
        !/^(?:[1-9]|[12]\d|3[0-2])$/.test(parts[1])
      )
        return true;
      const ip = oct.reduce((a, b) => a * 256 + Number(b), 0);
      return (
        ip % 2 ** (32 - Number(parts[1])) !== 0 ||
        !(
          oct[0] === "10" ||
          (oct[0] === "172" && +oct[1] >= 16 && +oct[1] <= 31) ||
          (oct[0] === "192" && oct[1] === "168")
        )
      );
    }) ||
    routes.length !== new Set(routes).size
  )
    throw Error("仅支持发布不重复的本地私有 IPv4 网段，请核对 CIDR");
  if (routes.length) policy.Routes = routes;
  if (mode === "set") {
    if (!routes.length) throw Error("缺少要发布的网段");
    return { policy, skipped: [], connection: null };
  }
  for (const [key, field] of [
    ["accept-dns", "AcceptDNS"],
    ["accept-routes", "AcceptRoutes"],
    ["advertise-exit-node", "Exit"],
  ] as const)
    if (flags.has(key)) policy[field] = get(key) === "true";
  // Some copied commands escape the scheme colon. Keep all other input literal.
  const url = get("login-server").replace(/^https\\:\/\//i, "https://");
  if (
    url &&
    !/^https:\/\/(?:\[[\da-f:.]+\]|[\da-z.-]+)(?::\d{1,5})?\/?$/i.test(url)
  )
    throw Error("控制面必须是 HTTPS 根地址");
  let server = "";
  if (url)
    try {
      const u = new URL(url);
      if (
        u.port === "0" ||
        !u.hostname ||
        (!u.hostname.startsWith("[") &&
          u.hostname
            .split(".")
            .some(
              (label) => !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label),
            ))
      )
        throw Error();
      server = u.origin;
    } catch {
      throw Error("控制面地址或端口无效");
    }
  const key = get("auth-key");
  if (
    !(
      server
        ? /^(?:[a-fA-F0-9]+|hskey-auth-[a-zA-Z0-9_-]+)$/
        : /^tskey-auth-[a-zA-Z0-9_-]+$/
    ).test(key) ||
    key.length > 512 ||
    key === "hskey-auth-REPLACE_AFTER_SAVE"
  )
    throw Error("预授权密钥缺失或不完整，请复制保存后的命令");
  const hostname = get("hostname"),
    tags = get("advertise-tags");
  if (
    hostname &&
    !/^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/.test(hostname)
  )
    throw Error("设备名称无效");
  if (
    tags &&
    (tags.split(",").length > 16 ||
      tags.split(",").some((t) => !/^tag:[a-z][a-z0-9-]{0,62}$/.test(t)))
  )
    throw Error("节点标签无效");
  const skipped = Object.keys(extra)
    .filter((k) => flags.has(k) && get(k) !== "false")
    .map((k) => extra[k]);
  return {
    policy,
    skipped,
    connection: {
      Server: server,
      Hostname: hostname,
      Tags: tags,
      Key: key,
      Force: get("force-reauth") === "true",
    },
  };
}
