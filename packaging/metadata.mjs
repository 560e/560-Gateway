import {
  readFileSync as read,
  writeFileSync as write,
  mkdirSync,
  existsSync,
  readdirSync,
} from "node:fs";
const json = (p) => JSON.parse(read(p));
const lock = json("components.lock.json");
mkdirSync("dist", { recursive: true });
write(
  "dist/mihomo.lock",
  Object.entries(lock.mihomo.linux)
    .map(([a, m]) => [a, m.url, m.sha256].join(" "))
    .join("\n") + "\n",
);
const npm = Object.entries(json("web/package-lock.json").packages)
  .filter(([k]) => k)
  .map(([k, v]) => ({
    type: "library",
    name: k.split("node_modules/").pop(),
    version: v.version,
    scope: v.dev ? "excluded" : "required",
    ...(v.license ? { licenses: [{ license: { name: v.license } }] } : {}),
  }));
const modules = Array.from(
  read("go.mod", "utf8").matchAll(/^\s+([^\s]+) (v\S+)/gm),
  (m) => ({ type: "library", name: m[1], version: m[2] }),
);
write(
  "dist/sbom.cdx.json",
  JSON.stringify(
    {
      bomFormat: "CycloneDX",
      specVersion: "1.5",
      version: 1,
      metadata: {
        component: {
          type: "application",
          name: "560-gateway",
          version: "1.0.0-alpha.19",
        },
      },
      components: [...modules, ...npm],
    },
    null,
    2,
  ),
);
let notices = read("THIRD_PARTY_NOTICES.md", "utf8");
for (const pkg of npm.filter((x) => x.scope === "required")) {
  const dir = "web/node_modules/" + pkg.name;
  if (!existsSync(dir)) continue;
  const license = readdirSync(dir).find((x) => /^licen[cs]e(\.\w+)?$/i.test(x));
  if (license)
    notices +=
      "\n\n## " + pkg.name + "\n\n" + read(dir + "/" + license, "utf8");
}
write("dist/notices.txt", notices);
