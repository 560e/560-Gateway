package core

import (
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"syscall"
	"time"
)

// Parse hook metadata without returning foreign rules or addresses to the UI.
type firewallRow struct {
	Table, Name, Hook, Policy string
	Priority                  int `json:"prio"`
}

func inspectHooks(raw []byte) ([]string, error) {
	var rules struct {
		Nftables []struct {
			Chain *firewallRow
			Rule  *struct {
				Table, Chain string
				Expr         []json.RawMessage
			}
		}
	}
	if json.Unmarshal(raw, &rules) != nil || rules.Nftables == nil {
		return nil, Offline
	}
	var hooks []string
	base := map[string]bool{}
	for _, obj := range rules.Nftables {
		c := obj.Chain
		if c == nil || c.Table == "gateway560" || c.Table == "gw560_mesh" || c.Table == "gw560_link" {
			continue
		}
		if c.Hook != "input" && c.Hook != "prerouting" && c.Hook != "forward" {
			continue
		}
		base[c.Table+"/"+c.Name] = true
		hooks = append(hooks, c.Hook)
		if c.Policy == "drop" {
			return hooks, errors.New("已有防火墙使用默认丢弃策略，请先核对转发与管理入口")
		}
		if c.Hook == "prerouting" && c.Priority == -150 && c.Table != "mangle" {
			return hooks, errors.New("存在同优先级的预路由链，请核对其他 VPN 或代理")
		}
	}
	for _, obj := range rules.Nftables {
		r := obj.Rule
		if r == nil || r.Table == "gateway560" || r.Table == "gw560_mesh" || r.Table == "gw560_link" {
			continue
		}
		for _, part := range r.Expr {
			var expr map[string]json.RawMessage
			if json.Unmarshal(part, &expr) != nil {
				return hooks, Offline
			}
			if expr["tproxy"] != nil {
				return hooks, errors.New("系统已有透明代理入口")
			}
			if base[r.Table+"/"+r.Chain] && (expr["reject"] != nil || expr["drop"] != nil) && len(r.Expr) == 1 {
				return hooks, errors.New("已有防火墙链无条件拒绝流量")
			}
		}
	}
	return hooks, nil
}
func hookCheck() ([]string, error) {
	b, e := Run(3, "nft", "-j", "list", "ruleset")
	if e != nil {
		return nil, errors.New("无法核对 nftables 规则")
	}
	return inspectHooks(b)
}
func socketCapability() bool {
	fd, e := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0)
	if e != nil {
		return false
	}
	defer syscall.Close(fd)
	return syscall.SetsockoptInt(fd, syscall.SOL_IP, syscall.IP_TRANSPARENT, 1) == nil
}
func tproxyProbe() bool {
	probe := "table inet probe" + Token()[:10] + " {\nchain test { type filter hook prerouting priority mangle; policy accept;\n ct state new meta l4proto { tcp, udp } tproxy ip to 127.0.0.1:7893 accept\n}\n}\n"
	return pipeline("nft", probe, "-c", "-f", "-") == nil
}
func preflight(n Settings) Map {
	checks := []Map{}
	blocked := false
	add := func(name string, ok bool, note string, required bool) {
		if !ok && required {
			blocked = true
		}
		checks = append(checks, Map{"name": name, "ok": ok, "note": note, "required": required})
	}
	for _, spec := range []struct {
		bin  string
		need bool
	}{{"ip", true}, {"ss", true}, {"nft", true}, {"dnsmasq", false}, {"tailscale", false}, {Binary, false}} {
		_, e := exec.LookPath(spec.bin)
		add(spec.bin, e == nil, "未安装或不可执行", spec.need)
	}
	add("TUN", exists("/dev/net/tun"), "缺少内核组网设备", false)
	needTProxy := n.WorkMode != "tun" || n.IPv6
	add("IP_TRANSPARENT", socketCapability(), "缺少透明套接字能力", needTProxy)
	_, e := ipJSON("rule", "show")
	add("IPv4 策略路由", e == nil, "无法读取策略路由", true)
	r, err := ipJSON("route", "show", "default", "table", "main")
	add("默认路由", err == nil && len(r) > 0, "未检测到主路由表的 IPv4 出口", false)
	add("TPROXY 与连接跟踪", tproxyProbe(), "缺少 nftables 表达式或内核模块", needTProxy)
	err = conflictCheck()
	if err == nil {
		l, le := loadLease()
		if le != nil {
			err = le
		} else {
			_, err = l.owned()
			if err == nil {
				_, _, _, err = l.resources()
			}
		}
	}
	why := ""
	if err != nil {
		why = err.Error()
	}
	add("防火墙与路由资源", err == nil, why, true)
	st, e := fileTime("/run/560-gateway/recovery")
	add("独立恢复守护", e == nil && time.Since(st) < 12*time.Second, "恢复心跳失效，暂停变更", true)
	var vpn, container bool
	ifs, _ := net.Interfaces()
	for _, v := range ifs {
		if regexp.MustCompile("^(wg|tun|tap|ppp|zt|vpn)").MatchString(v.Name) {
			vpn = true
		}
		if regexp.MustCompile("^(br-|docker|podman|cni|veth)").MatchString(v.Name) {
			container = true
		}
	}
	other := []string{}
	if vpn {
		other = append(other, "检测到其他隧道接口，请核对路由优先级")
	}
	if container || exists("/run/docker.sock") {
		other = append(other, "检测到容器网络，请核对转发链")
	}
	if readTrim("/proc/net/ip_tables_names") != "" {
		other = append(other, "检测到旧版 iptables 表")
	}
	if n.Enabled && n.Gateway {
		live := func(name string, ok bool, note string) {
			add(name, ok, note, false)
			checks[len(checks)-1]["live"] = true
		}
		live("局域网 DNS 解析", n.DNS && probeDNS(n) == nil, "请启用局域网 DNS 并检查上游解析")
		if n.SmartDNS && n.DNS && n.Transparent {
			c := httpViaProxy(&url.URL{Scheme: "http", Host: "127.56.255.254:17894"}, 6*time.Second)
			resp, err := c.Get(delayURL)
			live("分流入口 · Google 204", err == nil && resp.StatusCode == 204, "请检查节点和分流规则")
			if resp != nil {
				resp.Body.Close()
			}
		}
	}
	if blocked {
		other = append(other, "透明旁路暂不可用，可独立检查组网和显式代理")
	}
	return Map{"checks": checks, "blocked": blocked, "warnings": other, "sshPort": sshPort()}
}
func fileTime(path string) (time.Time, error) {
	info, e := os.Stat(path)
	if e != nil {
		return time.Time{}, e
	}
	return info.ModTime(), nil
}
