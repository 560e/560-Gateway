package core

import (
 "net/netip"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
)

// No raw SSH peer addresses are saved. Only compare established connections on
// this machine's SSH port. An operator can require a second SSH session.
type Baseline struct {
	SSHPort      int
	SSH          []string `json:",omitempty"`
	Mesh         bool
	Default      string
	IPv6Defaults []string
}

func sshSessions(port int) ([]string, error) {
	b, e := Run(2, "ss", "-Hnt", "state", "established", "sport", "=", ":"+strconv.Itoa(port))
	if e != nil {
		return nil, e
	}
	var hashes []string
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) >= 4 {
			hashes = append(hashes, Hash(JSON(f[len(f)-2:])))
		}
	}
	return hashes, nil
}
func sshPort() int {
	p := 22
	if raw := readTrim("/etc/560-gateway/ssh-port"); raw != "" {
		p, _ = strconv.Atoi(raw)
		if p < 1 || p > 65535 {
			return 0
		}
	}
	b, e := Run(2, "ss", "-Hlnt", "sport", "=", ":"+strconv.Itoa(p))
	if e != nil || len(b) == 0 {
		return 0
	}
	return p
}
func upstream() (string, error) {
	r, e := ipJSON("route", "show", "default", "table", "main")
	if e != nil {
		return "", e
	}
	return Hash(JSON(r)), nil
}
func (c *Change) capture() error {
	b := Baseline{SSHPort: sshPort()}
	if c.RequireSSH && b.SSHPort == 0 {
		return errors.New("未检测到 SSH 监听，无法要求新 SSH 会话")
	}
	var e error
	if c.RequireSSH {
		b.SSH, e = sshSessions(b.SSHPort)
		if e != nil {
			return e
		}
	}
	b.Default, e = upstream()
	if e != nil {
		return errors.New("无法读取上游路由")
	}
	if _, e = net.InterfaceByName("tailscale0"); e == nil {
		st, err := (Tailscale{}).Status()
		b.Mesh = err == nil && st.BackendState == "Running"
	}
	if c.After.Kind == "mesh" && c.After.Exit {
		b.IPv6Defaults, e = ipv6Defaults()
		if e != nil {
			return errors.New("无法核对 IPv6 默认出口")
		}
	}
	c.Baseline = b
	return nil
}
func (c Change) checkPaths(confirm bool) error {
	b := c.Baseline
	if b.Default != "" {
		if v, e := upstream(); e != nil || v != b.Default {
			return errors.New("上游默认路由发生变化")
		}
	}
	if len(b.IPv6Defaults) > 0 {
		paths, err := ipv6Defaults()
		for _, p := range b.IPv6Defaults {
			if err != nil || !slices.Contains(paths, p) {
				return errors.New("IPv6 默认出口丢失")
			}
		}
	}
	if b.SSHPort > 0 && sshPort() != b.SSHPort {
		return errors.New("本机 SSH 监听不可用")
	}
	if b.Mesh || c.After.Kind == "mesh" {
		st, e := (Tailscale{}).Status()
		if e != nil || st.BackendState != "Running" {
			return errors.New("组网服务未恢复连接")
		}
	}
	if confirm && c.RequireSSH {
		now, e := sshSessions(b.SSHPort)
		if e != nil {
			return e
		}
		for _, v := range now {
			found := false
			for _, prev := range b.SSH {
				if v == prev {
					found = true
					break
				}
			}
			if !found {
				return nil
			}
		}
		return errors.New("请从管理电脑新建 SSH 连接并保持在线，然后再次确认")
	}
	return nil
}
func (j *Journal) checkCandidate(confirm bool) error {
	c := j.Change
	if e := c.checkPaths(confirm); e != nil {
		return e
	}
	n, p := j.Network, j.Proxy
	switch c.After.Kind {
 case "address":
 if !localIP(netip.MustParseAddr(c.After.LAN)){return Conflict}
	case linkKind:
		if c.After.Enabled {
			l, e := readLinkLease()
			if e != nil || l.Owner == "" || l.Pending || !linkListening() {
				return Offline
			}
			if ok, _, e := l.owned(); !ok || e != nil {
				return Conflict
			}
			if confirm && !j.linkProbe(c.After) {
				return Offline
			}
		}
	case "network":
		n = c.After
	case "proxy":
		p = c.After
	case "mesh":
		v, e := prefs()
		if e != nil || !same(v, c.After) || c.After.Exit && readTrim(v6Forward) != "1" || meshForward(c.After, true, j.Network) != nil {
			return Conflict
		}
	}
	if p.Enabled {
		if _, e := proxyAPI(Request{Op: "proxy/status"}, p, j.Secret); e != nil {
			return errors.New("代理控制器不可用")
		}
	}
	if !n.Enabled {
		return nil
	}
	l, e := loadLease()
	if e != nil || l.Owner == "" {
		return Conflict
	}
	if ok, e := l.owned(); e != nil || !ok || !validDevices(n) {
		return Conflict
	}
	if l.Forward && readTrim(l.forwardPath()) != "1" {
		return errors.New("LAN 转发不可用")
	}
	if n.requiresProxy() && !listenerHealthy(p.withIngress(n, j.candidateLink())) {
		return errors.New("透明入口不可用")
	}
	if n.Router != "" {
		r, e := ipJSON("route", "get", n.Router)
		if e != nil || len(r) == 0 || r[0].Dev != n.Interface {
			return errors.New("主路由路径异常")
		}
		neighbors, e := ipJSON("neigh", "show", "to", n.Router, "dev", n.Interface)
		if e != nil {
			return e
		}
		for _, row := range neighbors {
			for _, v := range row.State {
				if v == "FAILED" {
					return errors.New("主路由邻居不可达")
				}
			}
		}
	}
	if n.DNS {
		return probeDNS(n)
	}
	return nil
}
func listenerHealthy(s Settings) bool {
	port := ":" + strconv.Itoa(s.transparentPort())
	b, e := Run(2, "ss", "-H", "-lnut", "sport", "=", port)
	if s.IPv6 && (e != nil || strings.Count(string(b), "[::1]"+port) != 2) {
		return false
	}
	if s.WorkMode == "tun" {
		return readTrim(tunPath+"carrier") == "1" && readTrim(tunForward) == "1"
	}
	return e == nil && strings.Count(string(b), "127.0.0.1"+port) == 2 && strings.Contains(string(b), "udp") && strings.Contains(string(b), "tcp")
}
func (j *Journal) checkPending() error {
	c := &j.Change
	if c.Status != "awaiting_confirm" {
		return nil
	}
	if time.Now().Unix() >= c.Deadline {
		return j.rollback()
	}
	if e := j.checkCandidate(false); e != nil {
		c.Reason = e.Error()
		return j.rollback()
	}
	return nil
}
