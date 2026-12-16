// Run against a fresh disposable instance. Point GW560_TOKEN_FILE to its setup.token.
const { chromium } = require("playwright-core");
const fs = require("node:fs");
const crypto = require("node:crypto");
async function main() {
  if (!process.env.GW560_TOKEN_FILE) throw Error("GW560_TOKEN_FILE required");
  const url = process.env.GW560_TEST_URL || "http://127.0.0.1:56189";
  if (new URL(url).hostname !== "127.0.0.1")
    throw Error("Local test instance required");
  const browser = await chromium.launch({
    channel: process.env.BROWSER_CHANNEL || "msedge",
    headless: true,
  });
  try {
    const p = await browser.newPage({ viewport: { width: 1366, height: 850 } });
    const errors = [];
    const visit = async (i) => {
      const section = [
        "运行概览",
        "异地组网",
        "代理总览",
        "节点管理",
        "节点管理",
        "本地网络",
        "本地网络",
        "服务组件",
        "日志诊断",
        "系统设置",
        "代理总览",
        "代理总览",
      ][i];
      const tab = {
        2: "运行状态",
        10: "代理站点",
        11: "直连站点",
      }[i];
      const menu = p.locator("aside nav");
      await menu.waitFor({ state: "attached" });
      if (
        (await menu.locator("button").count()) !== 8 ||
        (await menu.locator("small").count()) !== 3
      )
        throw Error("Missing navigation groups or pages");
      const parent = menu.getByRole("button", { name: section, exact: true });
      await parent.click();
      if (i === 3 || i === 4) {
        await button("新增订阅").waitFor();
        await button("添加节点").waitFor();
        if (await p.locator(".section-tabs").count()) throw Error("Unexpected node tabs");
      }
      if (tab) {
        const tabs = p.locator(".section-tabs");
        const target = tabs.getByRole("link", { name: tab, exact: true });
        await target.click();
        await tabs
          .locator('[aria-current="page"]')
          .filter({ hasText: tab })
          .waitFor();
      }
      await p
        .locator('aside nav button[aria-current="page"]')
        .filter({ hasText: section })
        .waitFor({ state: "attached" });
    };
    const button = (name) => p.getByRole("button", { name, exact: true });
    const clickButton = (name) =>
      p.getByRole("button", { name, exact: true }).click();
    const closeEditor = async () => {
      await p.keyboard.press("Escape");
      await p.locator("dialog.edit-dialog").waitFor({ state: "detached" });
    };
    const checkHelp = async () => {
      await p.locator(".page-help").click();
      const help = p.locator("dialog.help-dialog[open]");
      await help.getByRole("heading").waitFor();
      if (
        !(await help.locator("dt").count()) ||
        (await help.evaluate((el) => el.scrollWidth > el.clientWidth))
      )
        throw Error("Help layout");
      await p.keyboard.press("Escape");
      await help.waitFor({ state: "detached" });
    };
    const checkWhite = async (selector, expected = "rgb(255, 255, 255)") => {
      const tinted = await p.locator(selector).evaluateAll(
        (nodes, expected) =>
          nodes
            .filter((node) => {
              const style = getComputedStyle(node);
              return (
                style.backgroundColor !== expected ||
                style.backgroundImage !== "none"
              );
            })
            .map((n) => [
              n.tagName,
              n.className,
              n.getAttribute("name"),
              getComputedStyle(n).backgroundColor,
            ]),
        expected,
      );
      if (tinted.length)
        throw Error(
          "Unexpected tinted background in " + JSON.stringify(tinted),
        );
    };
    const shot = async (name) => {
      if (!process.env.GW560_SHOTS) return;
      await p.screenshot({
        path: process.env.GW560_SHOTS + "/" + name + ".png",
        animations: "disabled",
      });
    };
    const checkNodeLayout = async (columns, height) => {
      const fields = p.locator("form:has([name=Network])");
      const row = await fields.evaluate((form) =>
        ["Name", "Type", "Server", "Port"].map((name) => {
          const input = form.elements.namedItem(name);
          const { top, height, left } = input.getBoundingClientRect();
          const text = document.createRange();
          text.selectNodeContents(input.labels[0].firstChild);
          const caption = text.getBoundingClientRect();
          const gap = top - caption.bottom;
          const inline =
            caption.bottom <= top &&
            gap < 18 &&
            Math.abs(left - caption.left) < 2;
          return { top, height, gap, inline };
        }),
      );
      if (
        row.filter((box) => box.top === row[0].top).length !== columns ||
        row.some((box) => box.height !== height || !box.inline)
      )
        throw Error("Unexpected node form layout " + JSON.stringify(row));
    };
    p.on("pageerror", (e) => errors.push(e.message));
    await p.goto(url);
    const pass = crypto.randomUUID();
    const fill = async () => {
      await p.fill("[name=Username]", "testadmin");
      await p.fill("[name=Password]", pass);
      await p.locator('form button[type="submit"]').click();
    };
    await p.fill(
      "[name=Token]",
      fs.readFileSync(process.env.GW560_TOKEN_FILE, "utf8").trim(),
    );
    await fill();
    await p.waitForSelector(".metrics");
    await p.getByText("已核对，继续", { exact: true }).click();
    await p.getByText("保留现有入口", { exact: true }).click();
    await p.locator(".onboarding summary").click();
    const checkTable = async (selector) => {
      const table = p.locator(selector + " table");
      await table.locator("tbody tr").first().waitFor();
      if (
        !(await table.evaluate(
          (t) =>
            t.tHead.rows[0].cells.length >= 3 &&
            Array.from(t.tBodies[0].rows).every(
              (r) => r.cells.length === t.tHead.rows[0].cells.length,
            ) &&
            t.parentElement.getBoundingClientRect().right <= innerWidth + 1,
        ))
      )
        throw Error("Table layout " + selector);
    };
    const checkServices = async () => {
      const tiles = p.locator(".service-tile");
      await tiles.nth(5).waitFor();
      if ((await tiles.count()) !== 6 || (await tiles.locator(".service-status .status-badge").count()) !== 6)
        throw Error("Service cards or statuses missing");
    };
    const checkCards = async (selector) => {
      await p
        .locator(selector + " .info-card")
        .first()
        .waitFor();
      const footerBottom = await p
        .locator("footer.legal")
        .evaluate(
          (footer) => footer.getBoundingClientRect().bottom - innerHeight,
        );
      if (Math.abs(footerBottom) > 1)
        throw Error("Copyright footer moved off the viewport on " + selector);
      const overflow = await p
        .locator(".info-card")
        .evaluateAll((cards) =>
          cards.some(
            (card) =>
              card.scrollWidth > card.clientWidth ||
              card.getBoundingClientRect().right > innerWidth + 1,
          ),
        );
      if (overflow) throw Error("Card overflow on " + selector);
      const compact = await p
        .locator(".info-card")
        .evaluateAll((cards) =>
          cards.every(
            (card) =>
              getComputedStyle(card.parentElement).gap ===
                (card.closest(".metrics")
                  ? innerWidth <= 800
                    ? "10px"
                    : innerWidth < 951 || innerHeight >= 1024
                      ? "16px"
                      : innerHeight >= 820
                        ? "12px"
                        : "8px"
                  : "4px") &&
              [null, "::before", "::after"].every(
                (part) =>
                  getComputedStyle(card, part).backgroundImage === "none",
              ),
          ),
        );
      if (!compact)
        throw Error("Unexpected card spacing or gradient on " + selector);
    };
    const resultDialog = p.locator("dialog.operation-result[open]");
    const dismiss = async () => {
      await resultDialog
        .getByRole("button", { name: "关闭", exact: true })
        .click();
      await resultDialog.waitFor({ state: "detached" });
    };
    const probes = [];
    const samplePeer = {
      dst: "192.168.1.25",
      dev: "eth0",
      lladdr: "02:01:02:03:04:05",
    };
    const currentURL = "**/api/v1/changes/current";
    const interfacesURL = "**/api/v1/system/interfaces";
    for (let i = 0; i < 10; i++) {
      let routing = {
        Strategy: "fixed",
        ProxySites: ["proxy.example"],
        DirectSites: ["direct.example"],
      };
      const proxy = () => ({
        settings: {
          Kind: "proxy",
          Mode: "rule",
          Enabled: true,
          Port: 7890,
          Routing: routing,
        },
        nodes: 1,
        items: [{ Name: "fixture", Type: "vless", UDP: true }],
      });
      let revision = 11;
      if (i === 2 || i === 6)
        await p.route(currentURL, (route) =>
          route.fulfill({
            json: {
              ok: true,
              data: {
                revision,
                status: "validated",
                deadline: Math.floor(Date.now() / 1000) - 120,
                network: { settings: {} },
                proxy: proxy(),
                meters: [
                  {
                    IP: "192.168.1.25",
                    Source: "LAN",
                    Upload: 100,
                    Download: 200,
                  },
                ],
              },
            },
          }),
        );
      if (i === 6)
        await p.route(interfacesURL, (route) =>
          route.fulfill({
            json: {
              ok: true,
              data: {
                interfaces: [{ name: "eth0", ips: ["192.168.1.2/24"] }],
                routes: [
                  { dst: "default", dev: "eth0", gateway: "192.168.1.1" },
                ],
              },
            },
          }),
        );
      if (i === 4) {
        await p.route("**/api/v1/proxy/batch", async (route) => {
          const nodes = route.request().postDataJSON().Settings.Devices;
          probes.push({ time: Date.now(), nodes });
          const data = nodes.map((Name, n) => ({
            Name,
            Delay: n === 1 ? 0 : probes.length === 3 ? 321 : 576,
          }));
          await route.fulfill({ json: { ok: true, data } });
        });
      }
      if (i === 4)
        await p.route(currentURL, async (route) => {
          const proxy = {
            settings: { Enabled: true },
            items: Array.from({ length: 21 }, (_, index) => ({
              Name: "test-node-" + index,
              Type: "vless",
            })),
          };
          await route.fulfill({ json: { ok: true, data: { proxy } } });
        });
      if (i === 5)
        await p.route(interfacesURL, (route) =>
          route.fulfill({
            json: {
              ok: true,
              data: {
                interfaces: [{ name: "eth0", ips: ["192.168.1.2/24"] }],
                routes: [
                  { dst: "default", dev: "eth0", gateway: "192.168.1.1" },
                ],
                neighbors: [
                  samplePeer,
                  samplePeer,
                  { ...samplePeer, dst: "192.168.1.1" },
                  { ...samplePeer, dev: "tailscale0", dst: "100.64.0.3" },
                ],
              },
            },
          }),
        );
      if (i === 6) await visit(0);
      await visit(i);
      await p.waitForSelector("fieldset .panel");
      if (i === 0) {
        // Two 5-second intervals are needed for the first line segment.
        await p.waitForSelector(".spark", { timeout: 18000 });
        const colors = await p
          .locator(".rates span")
          .evaluateAll((nodes) =>
            nodes.map((el) => getComputedStyle(el, "::before").backgroundColor),
          );
        if (colors.join() !== "rgb(34, 117, 236),rgb(11, 179, 155)")
          throw Error("Unexpected traffic series colors");
        if ((await p.locator(".metrics .info-card").count()) !== 4)
          throw Error("Missing dashboard metrics");
        await p.selectOption('[aria-label="流量时间范围"]', "30");
        await p.waitForSelector('html[data-theme="light"]');
        await p.getByRole("button", { name: "深色", exact: true }).click();
        await p.waitForSelector('html[data-theme="dark"]');
        for (const selector of [
          ".interface-status .status-badge",
          ".service-facts .status-badge",
        ]) {
          await p.locator(selector).first().waitFor();
        }
        if (
          await p
            .locator(".interface-status")
            .evaluateAll((rows) =>
              rows.some((row) =>
                [...row.childNodes].some(
                  (el) => !el.matches?.(".status-badge[data-tone]"),
                ),
              ),
            )
        )
          throw Error("Unstyled interface status");
        await p.locator(".host-status .status-badge").waitFor();
        await shot("dashboard-dark");
        await p.getByRole("button", { name: "浅色", exact: true }).click();
        await p.waitForSelector('html[data-theme="light"]');
        await p.getByRole("button", { name: "深色", exact: true }).click();
        await p.reload();
        await p.waitForSelector('html[data-theme="dark"] .metrics');
        if (
          (await p
            .locator(".metrics li")
            .first()
            .evaluate((el) => getComputedStyle(el).backgroundColor)) !==
          "rgb(25, 35, 48)"
        )
          throw Error("Dark surface");
        await p.getByRole("button", { name: "浅色", exact: true }).click();
        const toggle = p.locator(".nav-toggle");
        await toggle.click();
        if (
          (await p.locator("aside").boundingBox()).width > 70 ||
          !(await p.locator("nav button").first().isVisible())
        )
          throw Error("Collapsed sidebar");
        await toggle.click();
        await p.waitForSelector(".spark", { timeout: 18000 });
        await shot("dashboard");
        await checkCards(".service-facts");
      }
      await checkHelp();
      await checkWhite("header, .panel, .metrics .info-card");
      await checkWhite(
        "input:not([type=checkbox]):not([type=hidden]):not([type=color]), select:not(.page-heading select), textarea",
        "rgb(245, 247, 250)",
      );
      const current = p.locator("nav [aria-current=page]");
      await current.hover();
      await current.evaluate((el) =>
        Promise.all(el.getAnimations().map((a) => a.finished)),
      );
      if (
        (await current.evaluate(
          (el) => getComputedStyle(el).backgroundColor,
        )) !== "rgb(231, 241, 255)"
      )
        throw Error("Active navigation lost its highlight on hover");
      if (i === 1) {
        await p.route("**/api/v1/mesh/diagnostics", (route) =>
          route.fulfill({
            json: { ok: true, data: "Report: " + "line\n".repeat(200) },
          }),
        );
        await button("网络诊断").click();
        await resultDialog.getByText(/Report:/).waitFor();
        if (
          !(await resultDialog
            .locator(".operation-body")
            .evaluate((el) => el.scrollHeight > el.clientHeight))
        )
          throw Error("Long report should scroll inside dialog");
        await p.keyboard.press("Escape");
        await resultDialog.waitFor({ state: "detached" });
        await p.unroute("**/api/v1/mesh/diagnostics");
        const openImport = () => button("一键导入").click();
        const showMore = async () => {
          const menu = p.locator(".more-actions");
          if (!(await menu.evaluate((e) => e.open)))
            await menu.locator("summary").click();
        };
        await button("一键导入").waitFor();
        await clickButton("编辑连接配置");
        const fields = await p
          .locator("#mesh-connection .fields")
          .first()
          .evaluate((el) => {
            const row = el.querySelector("label"),
              input = row.querySelector("input");
            return [
              getComputedStyle(el).rowGap,
              getComputedStyle(row).rowGap,
              input.getBoundingClientRect().height,
            ];
          });
        if (fields.join() !== "8px,4px,32")
          throw Error("Desktop mesh spacing " + fields);
        await shot("mesh");
        const source = p.locator(".mesh-import input"),
          load = p.locator(".mesh-import button[type=submit]");
        await openImport();
        await shot("mesh-import");
        await source.fill("cancel");
        await p.keyboard.press("Escape");
        await openImport();
        if (
          (await source.inputValue()) ||
          !(await source.evaluate((e) => e === document.activeElement))
        )
          throw Error("Import dialog reset and focus");
        const sample = "hskey-auth-" + crypto.randomUUID();
        const cmd =
          "tailscale up --login-server=https://mesh.example.com --auth-key=" +
          sample +
          " --accept-dns=false --accept-routes=true --advertise-exit-node=false --advertise-routes=192.168.42.0/24 --hostname=lab-560 --advertise-tags=tag:office --force-reauth";
        let leaks = 0;
        const watch = (req) => {
          if (
            (req.postData() || "").includes(sample) ||
            req.url().includes(sample)
          )
            leaks++;
        };
        p.on("request", watch);
        await source.fill(cmd);
        await load.click();
        await dismiss();
        const prop = (name) => p.locator("[name=" + name + "]");
        if (
          (await source.count()) !== 0 ||
          (await prop("Key").inputValue()) !== sample ||
          (await prop("Key").getAttribute("type")) !== "password" ||
          (await prop("Hostname").inputValue()) !== "lab-560" ||
          (await prop("Server").inputValue()) !== "https://mesh.example.com" ||
          (await prop("Tags").inputValue()) !== "tag:office" ||
          !(await prop("Force").isChecked()) ||
          !(await prop("AcceptRoutes").isChecked()) ||
          (await prop("AcceptDNS").isChecked()) ||
          (await prop("Routes").inputValue()) !== "192.168.42.0/24"
        )
          throw Error("Mesh enrollment fields");
        await openImport();
        for (const bad of [
          cmd + " --reset=true --reset",
          cmd + "; echo bad",
          cmd.replace("https:", "http:"),
          cmd.replace("https:", "http\\:"),
          cmd.replace("https:", "https\\\\:"),
          cmd.replace(
            "mesh.example.com",
            "mesh.example.com\\@other.example.com",
          ),
          cmd.replace("mesh.example.com", "mesh.example.com/path"),
          cmd.replace(sample, "***"),
          cmd + " --unknown",
          cmd.replace("192.168.42.0/24", "192.168.42.3/24"),
        ]) {
          await source.fill(bad);
          await load.click();
          await p.locator(".mesh-import [role=alert]").waitFor();
          if ((await prop("Key").inputValue()) !== sample)
            throw Error("Partial import");
        }
        await p.keyboard.press("Escape");
        await p.getByText("清空导入", { exact: true }).click();
        if ((await prop("Key").inputValue()) !== "") throw Error("Mesh clear");
        await openImport();
        await source.fill("tailscale set --advertise-routes=10.0.0.0/8");
        await load.click();
        await dismiss();
        if ((await prop("Routes").inputValue()) !== "10.0.0.0/8" || leaks)
          throw Error("Mesh local only");
        // Stub the clipboard in this disposable context. Do not touch the host clipboard.
        await p.evaluate(
          (cmd) =>
            Object.defineProperty(navigator, "clipboard", {
              value: { readText: async () => cmd },
              configurable: true,
            }),
          cmd.replace(
            "https://mesh.example.com",
            '"https://[2001:db8::8]:8443"',
          ) + " --reset --ssh",
        );
        await openImport();
        await button("从剪贴板导入").click();
        await button("取消").click();
        if ((await prop("Key").inputValue()) !== "")
          throw Error("Cancelled import");
        await openImport();
        await load.click();
        await button("导入其余设置").click();
        if (
          (await prop("Server").inputValue()) !==
            "https://[2001:db8::8]:8443" ||
          !(await p.locator(".import-result").innerText()).includes("SSH") ||
          leaks
        )
          throw Error("Clipboard import");
        await dismiss();
        await p.getByText("清空导入", { exact: true }).click();
        const escaped =
          "tailscale up --login-server=https\\://mesh.example.com --auth-key=" +
          sample +
          " --accept-dns=false --accept-routes=true --advertise-exit-node=true --advertise-routes=192.168.50.0/24 --reset --force-reauth";
        await openImport();
        await source.fill(escaped);
        await load.click();
        await button("导入其余设置").click();
        if (
          (await prop("Server").inputValue()) !== "https://mesh.example.com" ||
          (await prop("Key").inputValue()) !== sample ||
          !(await p.locator(".import-result").innerText()).includes(
            "重置客户端偏好",
          ) ||
          leaks
        )
          throw Error("Escaped Mesh scheme or reset warning");
        await dismiss();
        p.off("request", watch);
        const saveProfile = p.getByRole("button", {
          name: "保存配置",
          exact: true,
        });
        await saveProfile.click();
        await dismiss();
        await p
          .locator(".profile-state")
          .filter({ hasText: "组网配置已保存" })
          .waitFor();
        await p.reload();
        await visit(1);
        await p
          .locator(".profile-state")
          .filter({ hasText: "组网配置已保存" })
          .waitFor();
        if (
          (await prop("Server").inputValue()) !== "https://mesh.example.com" ||
          (await prop("Routes").inputValue()) !== "192.168.50.0/24" ||
          !(await prop("Exit").isChecked()) ||
          !(await prop("Force").isChecked()) ||
          !(await prop("AcceptRoutes").isChecked()) ||
          (await prop("AcceptDNS").isChecked()) ||
          (await prop("Key").inputValue()) !== "" ||
          !(await prop("Reuse").isChecked())
        )
          throw Error("Escaped Mesh command save and reload");
        console.log(
          "Escaped HTTPS scheme, reset warning, policy flags and persistence passed",
        );
        await openImport();
        await source.fill(cmd);
        await load.click();
        await dismiss();
        if (await button("连接").isEnabled())
          throw Error("Unexpected managed test instance");
        await button("保存配置").click();
        await dismiss();
        await button("编辑连接配置").waitFor();
        await p
          .locator("form [role=status]")
          .filter({ hasText: "组网配置已保存" })
          .waitFor();
        await p.reload();
        await visit(1);
        await p
          .locator(".profile-state")
          .filter({ hasText: "组网配置已保存" })
          .waitFor();
        if (
          (await prop("Key").inputValue()) !== "" ||
          !(await prop("Reuse").isChecked()) ||
          (await prop("Server").inputValue()) !== "https://mesh.example.com" ||
          (await prop("Hostname").inputValue()) !== "lab-560" ||
          (await prop("Tags").inputValue()) !== "tag:office" ||
          !(await prop("Force").isChecked()) ||
          !(await prop("AcceptRoutes").isChecked()) ||
          (await prop("Routes").inputValue()) !== "192.168.42.0/24"
        )
          throw Error("Mesh profile reload");
        await clickButton("编辑连接配置");
        await prop("Hostname").fill("edited");
        await button("保存配置").click();
        await dismiss();
        await button("编辑连接配置").waitFor();
        await p
          .locator("form [role=status]")
          .filter({ hasText: "组网配置已保存" })
          .waitFor();
        if (!(await prop("Reuse").isChecked()))
          throw Error("Mesh key retention");
        p.once("dialog", (d) => d.accept());
        await showMore();
        await button("删除配置").click();
        await dismiss();
        await button("删除配置").waitFor({ state: "detached" });
        if (
          (await prop("Server").inputValue()) ||
          (await prop("Routes").inputValue()) ||
          (await prop("Reuse").count())
        )
          throw Error("Mesh profile deletion");
        console.log(
          "Offline Mesh profile save, refresh, edit and delete passed",
        );
        // An unavailable exit must not lock the imported selection or the subnet preview.
        const liveSettings = {
          Kind: "mesh",
          Routes: ["10.0.0.0/8"],
          AcceptRoutes: false,
          AcceptDNS: true,
          Exit: false,
        };
        const statusURL = "**/api/v1/mesh/status",
          planURL = "**/api/v1/changes/plan";
        const fakeState = {
          Managed: true,
          BackendState: "Running",
          Settings: liveSettings,
          ExitChecks: ["出口测试条件"],
          Peers: [
            {
              HostName: "hidden-peer",
              TailscaleIPs: ["100.100.10.1"],
              Online: true,
              Link: "直连",
            },
          ],
        };
        await p.route(statusURL, (r) =>
          r.fulfill({ json: { ok: true, data: fakeState } }),
        );
        const plans = [];
        await p.route(planURL, (r) => {
          plans.push(r.request().postDataJSON().Settings);
          return r.fulfill({ json: { ok: true, data: {} } });
        });
        await p.reload();
        await visit(1);
        await p
          .locator(".mesh-facts")
          .getByText("已连接", { exact: true })
          .first()
          .waitFor();
        if ((await p.locator(".mesh-facts .status-badge").count()) !== 3)
          throw Error("Mesh state badges");
        if ((await p.locator(".mesh-facts dt").count()) !== 4)
          throw Error("Mesh summary");
        if (
          (await p.getByText("可见组网节点", { exact: true }).count()) ||
          (await p.getByText(/hidden-peer/).count()) ||
          !(await button("网络诊断").isVisible()) ||
          !(await p.getByRole("heading", { name: "子网与出口" }).isVisible())
        )
          throw Error("Unexpected mesh sections");
        await openImport();
        await source.fill(escaped);
        await load.click();
        await button("导入其余设置").click();
        await dismiss();
        const preview = async (name) => {
          const res = p.waitForResponse(planURL);
          await button(name).click();
          await res;
          await dismiss();
          return plans.at(-1);
        };
        if (
          (await button("预览变更").isEnabled()) ||
          !(await prop("Exit").isEnabled())
        )
          throw Error("Exit gating");
        const onlySubnet = await preview("仅预览子网");
        if (
          onlySubnet.Exit ||
          onlySubnet.AcceptRoutes ||
          !onlySubnet.AcceptDNS ||
          onlySubnet.Routes.join() !== "192.168.50.0/24"
        )
          throw Error("Subnet isolation");
        await prop("Exit").uncheck();
        const all = await preview("预览变更");
        if (all.Exit || !all.AcceptRoutes || all.AcceptDNS)
          throw Error("Uncheck exit");
        fakeState.ExitChecks = [];
        await p.reload();
        await visit(1);
        await p
          .locator(".mesh-facts")
          .getByText("已连接", { exact: true })
          .first()
          .waitFor();
        await clickButton("编辑子网与出口");
        if (
          (await button("预览变更").isEnabled()) ||
          (await button("仅预览出口").isEnabled()) ||
          (await button("仅预览子网").isEnabled())
        )
          throw Error("Unchanged mesh policy");
        await prop("Exit").check();
        await prop("Routes").fill("192.168.18.0/24");
        const onlyExit = await preview("仅预览出口");
        if (
          !onlyExit.Exit ||
          onlyExit.Routes.join() !== "10.0.0.0/8" ||
          !onlyExit.AcceptDNS
        )
          throw Error("Exit isolation");
        await p.unroute(statusURL);
        await p.unroute(planURL);
        console.log(
          "Independent subnet and exit previews, blocked exit deselection passed",
        );
        console.log(
          "Mesh paste, simulated clipboard, masking, rejection, local-only import and subnet command passed",
        );
      }
      if (i === 3) await shot("subscriptions");
      if (i === 4) {
        const delays = p.locator(".proxy-nodes .latency-cell");
        await delays.first().getByText("576 ms").waitFor();
        await delays.nth(1).getByText("超时或失败").waitFor();
        await delays.last().getByText("576 ms").waitFor();
        await p.getByLabel("自动测速 · 每 2 秒").uncheck();
        if (
          probes[0].nodes.length !== 20 ||
          probes[1].nodes.join() !== "test-node-20" ||
          Math.abs(probes[1].time - probes[0].time - 2000) > 600
        )
          throw Error("Batch interval or rotation " + JSON.stringify(probes));
        await p
          .getByRole("button", { name: "测速", exact: true })
          .first()
          .click();
        await delays.first().getByText("321 ms").waitFor();
        await p.waitForTimeout(2200);
        if (
          probes.length !== 3 ||
          probes[2].nodes.join() !== "test-node-0" ||
          (await resultDialog.count())
        )
          throw Error("Manual result or pause");
        if (await p.locator("#node-editor").count())
          throw Error("Node editor open by default");
        await clickButton("添加节点");
        await checkNodeLayout(4, 32);
        await closeEditor();
        await clickButton("添加规则");
        await p.locator("dialog .inline-form").waitFor();
        await closeEditor();
        await shot("nodes");
        await checkTable(".proxy-nodes");
        await p.getByRole("button", { name: "选择前 20 个" }).click();
        if (
          (await p.locator(".proxy-nodes input:checked").count()) !== 20 ||
          !(await p.locator(".proxy-nodes input").last().isDisabled())
        )
          throw Error("Card selection limit");
        await p
          .getByRole("button", { name: "测速并排序", exact: true })
          .click();
        await delays.first().getByText("576 ms").waitFor();
        if (await resultDialog.count())
          throw Error("Batch latency opened a dialog");
        console.log("Inline automatic, manual, batch latency and pause passed");
        await p.unroute(currentURL);
        await p.setViewportSize({ width: 1024, height: 768 });
        await clickButton("添加节点");
        await checkNodeLayout(3, 32);
        await closeEditor();
        await p.setViewportSize({ width: 1366, height: 850 });
      }
      if (i === 5) {
        if (
          (await p.locator(".neighbors").count()) ||
          (await p.getByText("近期设备", { exact: true }).count())
        )
          throw Error("Unexpected recent devices panel");
        await p.locator(".clients tbody tr").first().waitFor();
        if ((await p.locator(".clients tbody tr").count()) !== 1)
          throw Error("LAN device filtering");
        await clickButton("整段接管");
        const policy = p.getByLabel(samplePeer.dst + " 上网策略");
        await policy.selectOption("deny");
        await clickButton("撤销");
        if ((await policy.inputValue()) !== "") throw Error("device reset");
        await clickButton("添加设备");
        await p.fill("[name=IP]", samplePeer.dst);
        await p.fill("[name=MAC]", samplePeer.lladdr);
        await p.getByRole("button", { name: "加入列表" }).click();
        await checkTable(".clients");
        await shot("clients");
        if (await p.locator(".device-plan").count())
          throw Error("Duplicate network form");
        await p.locator("#network-plan").waitFor();
        await p
          .locator(".clients")
          .getByRole("button", { name: "移除" })
          .click();
        await button("移除").waitFor({ state: "detached" });
        await p.locator(".clients tbody tr").waitFor();
        await p.unroute(interfacesURL);
      }
      if (i === 2 || i === 6) {
        const endpoint = "**/api/v1/changes/plan";
        const posted = [];
        const reviewEndpoint = "**/api/v1/changes/ui-review/*";
        let review;
        const ops = [];
        if (i === 2) {
          await p.route(reviewEndpoint, (route) => {
            const body = route.request().postDataJSON();
            if (
              body.Digest !== "ui-digest" ||
              body.expected_revision !== revision
            )
              throw Error("Wrong change token");
            const op = route.request().url().split("/").pop();
            ops.push(op);
            if (op === "apply") review.status = "awaiting_confirm";
            else if (op === "confirm" && review.status === "awaiting_confirm") {
              routing = review.after.settings.Routing;
              review = {
                ...review,
                revision: ++revision,
                status: "committed",
                proxy: proxy(),
              };
            } else throw Error("Review sequence");
            return route.fulfill({ json: { ok: true, data: review } });
          });
        }
        if (i === 6) {
          await p.route(reviewEndpoint, (route) => {
            if (route.request().postDataJSON().Digest !== "ui-digest")
              throw Error("Wrong preview digest");
            const op = route.request().url().split("/").pop();
            if (op !== "apply" && op !== "rollback")
              throw Error("Unexpected review action");
            review.status = op === "apply" ? "awaiting_confirm" : "rolled_back";
            review.deadline = Math.floor(Date.now() / 1000) + 120;
            return route.fulfill({ json: { ok: true, data: review } });
          });
        }
        await p.route(endpoint, async (route) => {
          posted.push(route.request().postDataJSON().Settings);
          if (i === 2)
            review = {
              revision,
              id: "ui-review",
              digest: "ui-digest",
              status: "validated",
              deadline: Math.floor(Date.now() / 1000) + 120,
              before: proxy(),
              after: {
                settings: {
                  ...proxy().settings,
                  Routing: posted.at(-1).Routing,
                },
              },
            };
          if (i === 6) {
            review = {
              id: "ui-review",
              digest: "ui-digest",
              deadline: Math.floor(Date.now() / 1000) + 600,
              timeout: 120,
              status: "validated",
              before: { settings: { Kind: "network", Gateway: false } },
              after: { settings: posted.at(-1) },
            };
            await p.route(currentURL, (r) =>
              r.fulfill({ json: { ok: true, data: review } }),
            );
          }
          return route.fulfill({ json: { ok: true, data: review || {} } });
        });
        if (i === 2) {
          await p.getByRole("heading", { name: /显式代理/ }).waitFor();
          await p.getByText("节点检测与切换记录", { exact: true }).click();
          await p.locator(".line .status-row .status-badge").first().waitFor();
          await clickButton("编辑分流设置");
          await p.locator(".meter-scroll").waitFor();
          await p.getByText("设备分流 · 0 台").click();
          await p.getByRole("button", { name: "添加设备策略" }).click();
          await p.locator(".device-route input").fill("192.168.1.25");
          await shot("routing");
          await clickButton("保存分流设置");
          const committed = async (n) => {
            await p.locator(".toast").filter({ hasText: "已保存" }).waitFor();
            if (
              ops.length !== 2 * n ||
              (await p.locator("dialog[open],.change-review").count())
            )
              throw Error("Unexpected review");
          };
          await committed(1);
          await button("编辑分流设置").waitFor();
          await p.locator('.section-tabs a[href="#proxy-sites"]').click();
          const proxied = p.getByLabel("代理站点列表"),
            direct = p.getByLabel("直连站点列表");
          if (
            (await proxied.inputValue()) !== "proxy.example" ||
            (await direct.count()) ||
            (await button("保存").isEnabled())
          )
            throw Error("Initial proxy sites");
          await proxied.fill("example.com\n203.0.113.1");
          await p
            .locator(".list-foot .status-badge")
            .filter({ hasText: "未保存" })
            .waitFor();
          await p.getByLabel("查找站点").fill("203");
          await clickButton("下一处");
          if ((await proxied.evaluate((x) => x.selectionStart)) !== 12)
            throw Error("Search sites");
          await shot("proxy-sites");
          await p.locator('.section-tabs a[href="#direct-sites"]').click();
          await direct.fill("example.cn");
          await clickButton("保存");
          await committed(2);
          if (
            routing.ProxySites.join() !== "proxy.example" ||
            routing.DirectSites.join() !== "example.cn"
          )
            throw Error("Leaked unsaved proxy draft");
          await p.locator('.section-tabs a[href="#proxy-sites"]').click();
          if ((await proxied.inputValue()) !== "example.com\n203.0.113.1")
            throw Error("Draft lost");
          await clickButton("保存");
          await committed(3);
          if (
            routing.ProxySites.length !== 2 ||
            routing.DirectSites.join() !== "example.cn" ||
            routing.Assignments[0].IP !== "192.168.1.25" ||
            (await button("保存").isEnabled())
          )
            throw Error("Site edit overwrote policy");
          await p.reload();
          await proxied.waitFor();
          await p.goBack();
          await direct.waitFor();
          await p.goForward();
          await proxied.waitFor();
          await p.setViewportSize({ width: 390, height: 844 });
          if (
            await p.evaluate(
              () => document.documentElement.scrollWidth > innerWidth,
            )
          )
            throw Error("Mobile site overflow");
          if (
            await p
              .locator(".list-foot")
              .evaluate((el) => el.getBoundingClientRect().bottom > innerHeight)
          )
            throw Error("Site totals below mobile fold");
          await shot("sites-mobile");
          await p.setViewportSize({ width: 1366, height: 850 });
          await p.unroute(reviewEndpoint);
          await visit(2);
        } else {
          await p
            .locator('select option[value="192.168.1.2"]')
            .waitFor({ state: "attached" });
          const probe = p.waitForResponse(
            (r) =>
              r.url().endsWith("/system/resolvers") &&
              r.request().method() === "POST",
          );
          await clickButton("重新检测");
          const checked = await (await probe).json();
          if (
            !checked.ok ||
            !Array.isArray(checked.data.Servers) ||
            !checked.data.Source
          )
            throw Error("System DNS");
          await clickButton("编辑网络设置");
          const headings = p.locator("#network-plan > .panel > h2");
          await headings.nth(1).waitFor();
          if (!(await headings.first().isVisible()) || await p.getByText("旁路网关",{exact:true}).count())
            throw Error("Network editor did not replace the summary");
          if (await button("收起网络设置").count())
            throw Error("Unexpected collapse control");
          if ((await p.getByLabel("LAN 入口").inputValue()) !== "192.168.1.2")
            throw Error("LAN interface detection");
          await clickButton("整段接管");
          await p.getByLabel("启用网关").check();
          await p.getByLabel("已确认范围和恢复方式").check();
          await shot("network");
          await p
            .getByRole("button", { name: "预览变更", exact: true })
            .click();
        }
        for (let n = 0; n < 25 && !posted.length; n++)
          await p.waitForTimeout(100);
        const x = posted[0];
        if (
          i === 2 &&
          (x?.Edit !== "routing" ||
            x.Routing.Assignments[0].IP !== "192.168.1.25" ||
            x.Routing.ProxySites.join() !== "proxy.example" ||
            x.Routing.DirectSites.length !== 1)
        )
          throw Error("Wrong site plan");
        if (
          i === 6 &&
          (!x?.Enabled ||
            !x.Gateway ||
            !x.NAT ||
            x.CIDR !== "192.168.1.0/24" ||
            x.Router !== "192.168.1.1" ||
            x.Clients.length)
        )
          throw Error("Wrong gateway plan");
        console.log(
          i === 2
            ? "Site and device form passed"
            : "Gateway without registered clients passed",
        );
        if (i === 6) {
          const dialog = p.locator("section.change-review");
          await dialog.locator("summary").first().click();
          const action = (name) => p.getByRole("button", { name, exact: true });
          await dialog.getByText("整个 LAN 网段", { exact: true }).waitFor();
          await shot("change-review");

          await action("应用并进行健康检查").click();
          await action("确认连接正常").waitFor();
          if (!(await dialog.getByText(/等待确认 · \d+ 秒/).isVisible()))
            throw Error("Missing confirmation countdown");
          await action("撤销").click();
          await dialog.waitFor({ state: "detached" });
          await dismiss();
          await p.unroute(reviewEndpoint);
          console.log("Inline change diff, countdown and rollback passed");
        }
        await p.unroute(currentURL);
        await p.unroute(endpoint);
        if (i === 6) await p.unroute(interfacesURL);
      }
      if (i === 7) {
        await checkServices();
        await shot("services");
      }
      if (i === 9) {
        if (await p.locator(".workspace + .onboarding").count())
          throw Error("Unexpected safety settings panel");
        await shot("system");
        for (const name of [
          "导出备份",
          "恢复备份",
          "升级与卸载命令",
          "安全模式",
        ]) {
          const toggle = p.locator("summary").filter({ hasText: name });
          await toggle.click();
          await toggle.click();
        }
      }
      console.log(await p.locator(".workspace").getAttribute("data-page"));
    }
    const title = "五六零人工智能网络平台";
    if (
      !(await p.title()).includes(title) ||
      !(await p.locator("footer").innerText()).includes("© 2026 五六零人工智能")
    )
      throw Error("site identity");
    p.setDefaultTimeout(9000);
    const saveSite = async (name) => {
      await button("保存站点设置").click();
      await dismiss();
      await button("编辑站点信息").waitFor();
      await p.waitForFunction((name) => document.title === name, name);
    };
    const testName = "测试网关 560";
    await clickButton("编辑站点信息");
    await p.fill("[name=site-name]", testName);
    await p.fill("[name=site-copyright]", "© 2026 本地测试");
    await p.fill("[name=site-filing]", "本地演示");
    await button("藏蓝").click();
    if ((await p.title()) !== title) throw Error("draft published");
    await saveSite(testName);
    await p.reload();
    await p.waitForSelector(".site-panel");
    if (!(await p.locator(".brand").innerText()).includes(testName))
      throw Error("site persistence");
    await p.click('[title="退出登录"]');
    await p.waitForSelector(".entrance");
    if (
      !(await p
        .locator("html")
        .evaluate((e) => e.hasAttribute("data-custom-color"))) ||
      !(await p.locator(".entrance section small").innerText()).includes(
        "本地演示",
      )
    )
      throw Error("anonymous site settings");
    await fill();
    await visit(9);
    await clickButton("编辑站点信息");
    await button("恢复站点默认值").click();
    await saveSite(title);
    console.log(
      "Site preview, save, reload, public login branding and reset passed",
    );
    await p.getByText("添加只读账号", { exact: true }).click();
    await p.fill("details [name=Username]", "observer");
    await p
      .locator("details [name=Password]:visible")
      .fill(crypto.randomUUID());
    await button("创建账户").click();
    await dismiss();
    await checkCards(".accounts");
    await p.locator("summary").filter({ hasText: "登录会话" }).click();
    await checkCards(".sessions");
    await p
      .locator(".sessions .status-badge")
      .filter({ hasText: "当前会话" })
      .waitFor();
    await button("禁用").click();
    await dismiss();
    await button("启用").click();
    await dismiss();
    await button("禁用").waitFor();
    p.once("dialog", (d) => d.accept());
    await button("删除").click();
    await dismiss();
    await button("禁用").waitFor({ state: "detached" });
    await visit(3);
    await clickButton("新增订阅");
    await p.fill("[name=Name]", "example");
    await p.fill("[name=URL]", "https://example.com/demo");
    await button("添加订阅").click();
    await dismiss();
    await checkTable(".subscriptions");
    await p.locator(".subscriptions .status-badge").first().waitFor();
    await clickButton("查看缓存");
    await p.locator("dialog.edit-dialog .status-badge").first().waitFor();
    await closeEditor();
    await button("编辑").click();
    await p.fill("[name=Name]", "paused");
    await p.check("[name=disabled]");
    await button("保存修改").click();
    await dismiss();
    await p.getByText("已暂停", { exact: true }).waitFor();
    p.once("dialog", (d) => d.accept());
    await button("删除").click();
    await dismiss();
    await p.getByText("暂无订阅", { exact: true }).waitFor();
    await clickButton("新增订阅");
    await p.fill("[name=Name]", "本地测试");
    const link =
      "vless://" +
      crypto.randomUUID() +
      "@example.org:443?security=tls&type=ws&path=%2Fsocket";
    await p.fill("[name=URL]", link);
    if (await p.locator("[name=daily]").count())
      throw Error("local link scheduled");
    await p.locator("[name=URL]").evaluate((input, uri) => {
      const data = new DataTransfer();
      data.setData("text", uri + "#One\r\n" + uri + "#Two");
      input.dispatchEvent(
        new ClipboardEvent("paste", {
          clipboardData: data,
          bubbles: true,
          cancelable: true,
        }),
      );
    }, link);
    await button("清空粘贴内容").waitFor();
    await button("添加订阅").click();
    await dismiss();
    await button("测试订阅").click();
    await p.getByText(/测试通过 · 2 个节点 · 1 个分组/).waitFor();
    await dismiss();
    await button("编辑").click();
    if (await p.inputValue("[name=URL]")) throw Error("link leaked");
    await p.fill("[name=Name]", "local");
    await button("保存修改").click();
    await dismiss();
    await button("新增订阅").waitFor();
    p.once("dialog", (d) => d.accept());
    await button("删除").click();
    await dismiss();
    await p.getByText("暂无订阅", { exact: true }).waitFor();
    console.log("VLESS batch paste, local test and masked edit passed");
    console.log(
      "Brand, viewer lifecycle and offline subscription edits passed",
    );
    await visit(2);
    await clickButton("编辑显式代理");
    await p.locator("[name=ControllerPort]").waitFor();
    for (const [name, value] of [
      ["ControllerPort", "9090"],
      ["TProxyPort", "7893"],
      ["DNSPort", "1053"],
    ]) {
      if ((await p.locator("[name=" + name + "]").inputValue()) !== value)
        throw Error("port " + name);
    }
    await visit(4);
    await clickButton("添加节点");
    await p.selectOption("select[name=Network]", "grpc");
    await p.fill("[name=Service]", "test-service");
    await closeEditor();
    await visit(6);
    await clickButton("编辑网络设置");
    await p.check("#network-plan [name=DNS]");
    await p.check("[name=ViaProxy]");
    await p.locator(".dns-extra summary").click();
    await p.fill("[name=TailDomain]", "tail.test");
    await visit(8);
    await p.getByLabel("事件级别").selectOption("3");
    await p.getByLabel("服务筛选").selectOption("dns");
    console.log("Advanced ports, transport, DNS and log filters rendered");
    await p.click('[title="退出登录"]');
    await p.waitForSelector("form");
    if (
      !(await p.locator(".brand").innerText()).includes(title) ||
      !(await p.locator(".entrance section small").innerText()).includes(
        "五六零人工智能",
      )
    )
      throw Error("login branding");
    await checkWhite(".entrance, .entrance input");
    const art = p.locator(".gateway-art");
    await art.waitFor();
    await art.evaluate(async (el) => {
      const image = new Image();
      image.src = getComputedStyle(el).backgroundImage.slice(5, -2);
      await image.decode();
    });
    const password = p.locator('[name="Password"]');
    await p.getByRole("button", { name: "显示密码" }).click();
    if ((await password.getAttribute("type")) !== "text")
      throw Error("Password not revealed");
    await p.getByRole("button", { name: "隐藏密码" }).click();
    if ((await password.getAttribute("type")) !== "password")
      throw Error("Password not masked");
    await shot("login");
    if (process.env.GW560_SHOTS) {
      await p.setViewportSize({ width: 833, height: 802 });
      await shot("login-tablet");
    }
    await p.setViewportSize({ width: 390, height: 844 });
    if (!(await p.locator(".entrance section > small").isVisible()))
      throw Error("Mobile login copyright is hidden");
    await shot("login-mobile");
    await fill();
    await p.waitForSelector(".metrics");
    for (let i = 0; i < 10; i++) {
      if (i === 0) {
        // Two 5-second intervals are needed for the first line segment.
        await p.waitForSelector(".spark", { timeout: 18000 });
        await shot("mobile");
      }
      await p.click(".mobile");
      await visit(i);
      await p.waitForSelector("fieldset .panel");
      if (
        await p.evaluate(
          () => document.documentElement.scrollWidth > innerWidth,
        )
      )
        throw Error("overflow " + i);
      await checkHelp();
      if (i === 4) {
        await clickButton("添加节点");
        await checkNodeLayout(1, 41);
        await closeEditor();
      }
      if (i === 2) {
        for (const name of ["代理站点", "直连站点"]) {
          await p.locator(".section-tabs").getByRole("link", { name }).click();
          await p
            .locator(".workspace[data-page=" + name + "]")
            .waitFor({ state: "attached" });
          await checkHelp();
        }
      }
      if (i === 7) await checkServices();
      if (i === 9) await shot("system-mobile");
    }
    if (errors.length) throw Error(errors.join("\n"));
    console.log(
      "White content panels, desktop and mobile navigation, live charts and selected tab highlight passed",
    );
  } finally {
    await browser.close();
  }
}
main().catch((e) => {
  console.error(e.message);
  process.exitCode = 1;
});
