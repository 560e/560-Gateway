package core

import (
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Peer struct {
	ID                              string
	Expired                         bool
	HostName                        string
	TailscaleIPs                    []string
	Online, ExitNodeOption          bool
	CurAddr, Relay                  string
	AllowedIPs, PrimaryRoutes, Tags []string
	Link                            string
}
type MeshEvent struct {
	Time          int64
	Route, Status string
}
type MeshStatus struct {
	RemoteSubnets         []RemoteSubnet
	History               []MeshEvent
	ExitChecks            []string
	IPv6Ready             bool
	BackendState, Version string
	TailscaleIPs          []string
	Self                  *Peer
	Peers                 []Peer
	Approval              string
	RouteStates           map[string]string
	Settings              *Settings
	Managed               bool
	AuthorizedServer      string
	ControlPinned         bool
}
type MeshAdapter interface {
	Status() (MeshStatus, error)
	Set(Settings) error
}
type Tailscale struct{}

func (ts Tailscale) Status() (MeshStatus, error) {
	var st MeshStatus
	var raw struct {
		MeshStatus
		Peer map[string]Peer
	}
	b, e := Run(4, "tailscale", "status", "--json")
	if json.Unmarshal(b, &raw) != nil || raw.BackendState == "" {
		return st, Offline
	}
	st = raw.MeshStatus
	if st.Self != nil {
		st.Self.CurAddr = ""
	}
	st.IPv6Ready = readTrim(v6Forward) == "1"
	if _, err := ipv6Plan(); err != nil {
		st.ExitChecks = append(st.ExitChecks, err.Error())
	}
	if st.BackendState != "Running" || st.Self == nil || st.Self.Expired {
		st.ExitChecks = append(st.ExitChecks, "需有效的组网身份和连接")
	}
	if _, e := net.InterfaceByName("tailscale0"); e != nil {
		st.ExitChecks = append(st.ExitChecks, "需要内核组网接口")
	}
	if routes, e := ipJSON("route", "show", "default", "table", "main"); e != nil || len(routes) == 0 {
		st.ExitChecks = append(st.ExitChecks, "未检测到可用的默认出口")
	}
	for _, p := range raw.Peer {
		p.Link = "未知"
		if p.Online && p.CurAddr != "" {
			p.Link = "直连"
		} else if p.Online && p.Relay != "" {
			p.Link = "中继区域 " + p.Relay
		}
		p.CurAddr = ""
		st.Peers = append(st.Peers, p)
	}
	sort.Slice(st.Peers, func(i, k int) bool { return st.Peers[i].HostName < st.Peers[k].HostName })
	st.Approval = "未知，请到控制面核对审批与 ACL"
	st.Managed = exists("/etc/560-gateway/manage-mesh")
	if st.Managed {
		st.AuthorizedServer, st.ControlPinned, _ = authorizedControl()
		if prev, err := prefs(); err == nil {
			st.Settings = &prev
			st.RouteStates = approval(prev, st.Self)
			if st.BackendState != "Running" || st.Self == nil || st.Self.Expired {
				for key := range st.RouteStates {
					st.RouteStates[key] = "离线或身份不可用，审批未知"
				}
			}
			if len(st.RouteStates) == 0 {
				st.Approval = "未申请子网或出口"
			} else {
				st.Approval = "本机已配置通告，审批和访问权限以控制面为准"
			}
		}
	}
	if st.BackendState != "" {
		e = nil
	}
	return st, e
}
func exists(p string) bool { _, e := os.Stat(p); return e == nil }
func prefs() (Settings, error) {
	b, e := Run(4, "tailscale", "debug", "prefs")
	var p struct {
		AdvertiseRoutes   []string
		CorpDNS, RouteAll *bool
		ExitNodeID        string
	}
	if e != nil || json.Unmarshal(b, &p) != nil || p.CorpDNS == nil || p.RouteAll == nil || p.ExitNodeID != "" {
		return Settings{}, Conflict
	}
	s := Settings{Kind: "mesh", AcceptDNS: *p.CorpDNS, AcceptRoutes: *p.RouteAll}
	exits := 0
	for _, r := range p.AdvertiseRoutes {
		if r == "0.0.0.0/0" || r == "::/0" {
			exits++
			continue
		}
		if _, e := netip.ParsePrefix(r); e != nil {
			return s, Conflict
		}
		s.Routes = append(s.Routes, r)
	}
	if exits == 1 {
		return s, Conflict
	}
	s.Exit = exits == 2
	return s, nil
}
func localNets() []netip.Prefix {
	var r []netip.Prefix
	ifaces, _ := net.Interfaces()
	for _, i := range ifaces {
		if i.Name == "tailscale0" || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if p, e := netip.ParsePrefix(a.String()); e == nil {
				r = append(r, p.Masked())
			}
		}
	}
	return r
}
func meshCheck(s Settings, peers []Peer, nets []netip.Prefix) error {
	if len(s.Routes) > 16 {
		return Invalid
	}
	for _, r := range s.Routes {
		p, e := netip.ParsePrefix(r)
		if e != nil || p != p.Masked() || !p.Addr().IsPrivate() || !p.Addr().Is4() {
			return Invalid
		}
		found := false
		for _, n := range nets {
			if p == n {
				found = true
			}
		}
		if !found {
			return Conflict
		}
	}
	if s.AcceptRoutes {
		for _, peer := range peers {
			for _, r := range peer.AllowedIPs {
				p, e := netip.ParsePrefix(r)
				if e != nil {
					return Conflict
				}
				for _, n := range nets {
					if p.Bits() != 0 && p.Overlaps(n) {
						return errors.New("远端路由与本地网络重叠")
					}
				}
			}
		}
	}
	return nil
}
func (ts Tailscale) Set(s Settings) error {
	_, e := Run(8, "tailscale", "set", "--accept-dns="+strconv.FormatBool(s.AcceptDNS), "--accept-routes="+strconv.FormatBool(s.AcceptRoutes), "--advertise-routes="+strings.Join(s.Routes, ","), "--advertise-exit-node="+strconv.FormatBool(s.Exit))
	return e
}

var hostPattern = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")

func ValidControl(raw string) bool {
	if raw == "" {
		return true
	} // built-in Tailscale control
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || raw != "https://"+u.Host || u.User != nil || u.Hostname() == "" || len(u.Hostname()) > 253 || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	if strings.HasPrefix(u.Host, "[") {
		ip, err := netip.ParseAddr(u.Hostname())
		return err == nil && ip.Is6() && ip.Zone() == ""
	}
	for _, label := range strings.Split(u.Hostname(), ".") {
		if !hostPattern.MatchString(label) {
			return false
		}
	}
	return true
}

const webControl = State + "/control-url"

// An administrator's explicit system pin takes precedence over web approval.
func authorizedControl() (string, bool, error) {
	for _, path := range []string{"/etc/560-gateway/control-url", webControl} {
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		server := strings.TrimSpace(string(b))
		if err != nil || server == "" || !ValidControl(server) {
			return "", false, errors.New("本机控制面授权记录无效")
		}
		return server, path != webControl, nil
	}
	return "", false, nil
}

func meshAction(q Request) (any, error) {
	ts := Tailscale{}
	if q.Op == "mesh/status" || q.Op == "mesh/peers" {
		return ts.Status()
	}
	if q.Op == "mesh/diagnostics" {
		args := []string{"netcheck"}
		if q.Peer != "" {
			st, e := ts.Status()
			if e != nil {
				return nil, e
			}
			found := false
			for _, p := range st.Peers {
				for _, ip := range p.TailscaleIPs {
					if ip == q.Peer && net.ParseIP(ip) != nil {
						found = true
					}
				}
			}
			if !found {
				return nil, Invalid
			}
			// A relayed reply is a successful reachability and latency sample.
			args = []string{"ping", "--until-direct=false", "--timeout=3s", "--c=2", q.Peer}
		}
		b, e := Run(12, "tailscale", args...)
		if e != nil {
			return nil, e
		}
		return string(b), nil
	}
	if !exists("/etc/560-gateway/manage-mesh") {
		return nil, errors.New("仅监控。需本机授权管理 Tailscale")
	}
	if q.Confirm != q.Op {
		return nil, Invalid
	}
	switch q.Op {
	case "mesh/disconnect", "mesh/logout":
		cmd := "down"
		if q.Op == "mesh/logout" {
			cmd = "logout"
		}
		_, e := Run(10, "tailscale", cmd)
		return cmd, e
	case "mesh/connect":
		if len(q.Settings.Tags) > 16 {
			return nil, Invalid
		}
		args := []string{"up", "--json", "--timeout=12s", "--accept-routes=false", "--accept-dns=false"}
		if len(q.Settings.Tags) > 0 {
			for _, tag := range q.Settings.Tags {
				if !regexp.MustCompile("^tag:[a-z][a-z0-9-]{0,62}$").MatchString(tag) {
					return nil, Invalid
				}
			}
			args = append(args, "--advertise-tags="+strings.Join(q.Settings.Tags, ","))
		}
		if !ValidControl(q.Server) || q.AuthorizeServer != "" && q.AuthorizeServer != q.Server {
			return nil, Invalid
		}
		previous, pinned, err := authorizedControl()
		if err != nil {
			return nil, err
		}
		if pinned && previous != q.Server {
			return nil, errors.New("设备已由系统管理员锁定其他控制面，请核对接入命令")
		}
		approve := q.Server != "" && previous != q.Server
		if approve && q.AuthorizeServer != q.Server {
			return nil, errors.New("请在网页核对并授权此控制面后重新连接")
		}
		if q.Server != "" {
			args = append(args, "--login-server="+q.Server)
		}
		if q.Hostname != "" {
			if !hostPattern.MatchString(q.Hostname) {
				return nil, Invalid
			}
			args = append(args, "--hostname="+q.Hostname)
		}
		if q.Force {
			args = append(args, "--force-reauth")
		}
		if q.Key != "" {
			if len(q.Key) > 512 || strings.ContainsAny(q.Key, " \r\n\t") {
				return nil, Invalid
			}
			f, e := os.CreateTemp("/run/560-gateway", "key-")
			if e != nil {
				return nil, Offline
			}
			defer os.Remove(f.Name())
			_, e = f.WriteString(q.Key)
			f.Close()
			if e != nil {
				return nil, Offline
			}
			args = append(args, "--auth-key=file:"+f.Name())
		}
		b, e := Run(16, "tailscale", args...)
		var login struct{ AuthURL string }
		json.NewDecoder(strings.NewReader(string(b))).Decode(&login)
		u, parseErr := url.Parse(login.AuthURL)
		interactive := parseErr == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
		if e != nil && !interactive {
			return nil, e
		}
		if approve && Atomic(webControl, []byte(q.Server+"\n")) != nil {
			return nil, errors.New("连接请求已发送，但授权保存失败，请检查网关存储空间")
		}
		if interactive {
			return login, nil
		}
		return ts.Status()
	}
	return nil, Invalid
}

func approval(s Settings, self *Peer) map[string]string {
	out := map[string]string{}
	for _, cidr := range s.Routes {
		out[cidr] = "已申请，审批未知"
		if self != nil {
			if len(self.AllowedIPs) > 0 {
				out[cidr] = "已申请，尚未下发，请核对审批"
			}
			for _, r := range self.AllowedIPs {
				if r == cidr {
					out[cidr] = "控制面已下发"
				}
			}
			for _, r := range self.PrimaryRoutes {
				if r == cidr {
					out[cidr] = "已成为主路由"
				}
			}
		}
	}
	if s.Exit {
		out["出口节点"] = "已申请，审批未知"
		if self != nil && len(self.AllowedIPs) > 0 {
			out["出口节点"] = "已申请，暂不可供选择，请核对审批"
		}
		if self != nil && (self.ExitNodeOption || (slices.Contains(self.AllowedIPs, "0.0.0.0/0") && slices.Contains(self.AllowedIPs, "::/0"))) {
			out["出口节点"] = "已批准，可供选择"
		}
	}
	return out
}

// Observe only what this client has received. Never infer a remote ACL decision.
func (st *MeshStatus) track() {
	if st.Settings == nil {
		return
	}
	const path = State + "/mesh-history.json"
	var saved struct {
		Last   map[string]string
		Events []MeshEvent
	}
	_ = json.Unmarshal([]byte(readTrim(path)), &saved)
	changes := map[string]string{}
	for route, state := range st.RouteStates {
		if saved.Last[route] != state {
			changes[route] = state
		}
	}
	for route := range saved.Last {
		if _, ok := st.RouteStates[route]; !ok {
			changes[route] = "已撤回"
		}
	}
	for route, state := range changes {
		saved.Events = append(saved.Events, MeshEvent{time.Now().Unix(), route, state})
	}
	if len(saved.Events) > 40 {
		saved.Events = saved.Events[len(saved.Events)-40:]
	}
	if len(changes) > 0 {
		saved.Last = st.RouteStates
		_ = Atomic(path, JSON(saved))
	}
	st.History = saved.Events
}
