package core

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/signal"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Change struct {
	IPAdded            bool
	AppliedAt          int64
	Baseline           Baseline
	Timeout            int
	RequireSSH         bool
	Reason             string
	ID, Digest, Status string
	Deadline           int64
	Before, After      Settings
	Rules              string
	R                  Resources
}
type Journal struct {
	Performance                string
	FixedIP                    string
	Switches                   []SwitchEvent `json:",omitempty"`
	Revision                   int
	Secret                     string
	Proxy, Network, Mesh, Link Settings
	Change                     Change
}

func (j *Journal) save() error {
	if Atomic(State+"/journal.json", JSON(j)) != nil {
		return Offline
	}
	return nil
}
func publicSettings(s Settings) Map {
	if s.Kind == "proxy" {
		s.Acceleration = accelerationSettings(s.Acceleration)
	}
	var p Profile
	if s.YAML != "" {
		p, _ = Parse(s.YAML)
	}
	s.YAML = ""
	s.Password = ""
	s.Item = Node{}
	items := []Map{}
	for _, n := range p.Proxies {
		items = append(items, Map{"Name": n.Name, "Type": n.Type, "Port": n.Port, "Network": n.Network, "TLS": n.TLS, "UDP": n.UDP, "AlterID": n.AlterID})
	}
	return Map{"settings": s, "nodes": len(p.Proxies), "rules": p.Rules, "items": items, "groups": p.Groups}
}
func (j *Journal) view() Map {
	c := j.Change
	return Map{"disableLink": j.disablesMeshLink(), "light": Lightweight(), "performance": j.Performance, "switches": j.Switches, "meters": meterView(j.Network, j.Link), "link": j.linkView(), "reason": c.Reason, "timeout": c.Timeout, "requireSSH": c.RequireSSH, "revision": j.Revision, "id": c.ID, "digest": c.Digest, "status": c.Status, "deadline": c.Deadline, "before": publicSettings(c.Before), "after": publicSettings(c.After), "proxy": publicSettings(j.Proxy), "network": publicSettings(j.Network), "rules": c.Rules, "resources": c.R, "runtime": runtimeView()}
}
func active(s string) bool {
	return s == "applying" || s == "awaiting_confirm" || s == "rolling_back" || s == "rollback_failed"
}
func (j *Journal) plan(q Request) (any, error) {
	if active(j.Change.Status) || j.Revision != q.Expected {
		return nil, Conflict
	}
	if q.Timeout == 0 {
		q.Timeout = 120
	}
	if q.Timeout < 60 || q.Timeout > 600 {
		return nil, Invalid
	}
	s := q.Settings
	var old Settings
	switch s.Kind {
	case "performance":
		if s.Mode != "auto" && s.Mode != "light" && s.Mode != "standard" {
			return nil, Invalid
		}
		old = Settings{Kind: s.Kind, Mode: j.Performance}
		if old.Mode == "" {
			old.Mode = "auto"
		}
		s = Settings{Kind: s.Kind, Mode: s.Mode}
	case "address":
		var err error
		old, s, err = j.addressPlan(s)
		if err != nil {
			return nil, err
		}
	case linkKind:
		old = j.Link
		old.Kind = linkKind
		var err error
		if s, err = j.prepareLink(s); err != nil {
			return nil, err
		}
	case "network":
		c := Change{ID: Token(), Timeout: q.Timeout, RequireSSH: q.RequireSSH, Status: "validated", Deadline: time.Now().Unix() + 600}
		if e := j.planLAN(s, &c); e != nil {
			return nil, e
		}
		c.Digest = Hash(JSON(c))
		j.Change = c
		return j.view(), j.save()
	case "proxy":
		policy := j.Proxy.Routing
		accel := accelerationSettings(j.Proxy.Acceleration)
		if s.Edit == "acceleration" {
			if !j.Proxy.Enabled || s.Acceleration == nil || s.Routing == nil {
				return nil, Invalid
			}
			accel = s.Acceleration
			var r RoutePolicy
			if policy != nil {
				r = *policy
			}
			r.Strategy = s.Routing.Strategy
			policy = &r
			s = j.Proxy
		} else if s.Edit == "routing" {
			if !j.Proxy.Enabled {
				return nil, errors.New("请先导入订阅并启用代理")
			}
			policy = s.Routing
			s = j.Proxy
		} else if s.Edit != "" {
			updated, e := editProfile(j.Proxy, s)
			if e != nil {
				return nil, e
			}
			s = updated
		}
		if j.Network.requiresProxy() && (!s.Enabled || s.LAN != j.Proxy.LAN) {
			return nil, errors.New("请先停用透明代理，再停止内核或变更监听地址")
		}
		if j.Network.Enabled && j.Network.ViaProxy && j.Network.DNS && (!s.Enabled || s.ProxyDNS != j.Proxy.ProxyDNS || s.dnsPort() != j.Proxy.dnsPort()) {
			return nil, errors.New("请先停用 LAN DNS 的内核上游")
		}
		if j.Network.requiresProxy() && s.transparentPort() != j.Proxy.transparentPort() {
			return nil, errors.New("请先停用透明代理再变更端口")
		}
		old = j.Proxy
		old.Kind = "proxy"
		if s.Enabled {
			s = Settings{Kind: "proxy", Acceleration: accel, ControllerPort: s.controllerPort(), TProxyPort: s.transparentPort(), DNSPort: s.dnsPort(), ProxyDNS: s.ProxyDNS, Enabled: true, Mode: s.Mode, Port: s.Port, LAN: s.LAN, Interface: s.Interface, CIDR: s.CIDR, Devices: s.Devices, YAML: s.YAML, Password: s.Password}
			if s.LAN == "" {
				s.Password = ""
				s.Interface = ""
				s.Devices = nil
				s.CIDR = ""
			}
			if s.YAML == "" {
				s.YAML = old.YAML
			}
			if s.Password == "" && s.LAN == old.LAN {
				s.Password = old.Password
			}
			profile, e := Parse(s.YAML)
			if e != nil {
				return nil, e
			}
			if s.Routing, e = cleanPolicy(policy, profile); e != nil {
				return nil, e
			}
			if err := portsFree(s, old); err != nil {
				return nil, err
			}
			if _, e := Generate(s.withIngress(j.Network, j.Link), j.Secret); e != nil {
				return nil, e
			}
		} else {
			s = old
			s.Enabled = false
		}
		if e := linkNode(j.Link, s); e != nil {
			return nil, e
		}
	case "mesh":
		st, e := (Tailscale{}).Status()
		if e != nil || !st.Managed || st.Settings == nil || st.BackendState != "Running" {
			return nil, Offline
		}
		old = *st.Settings
		s = Settings{Kind: "mesh", Routes: s.Routes, Exit: s.Exit, AcceptDNS: s.AcceptDNS, AcceptRoutes: s.AcceptRoutes}
		if s.Exit && len(st.ExitChecks) > 0 {
			return nil, errors.New(strings.Join(st.ExitChecks, "，"))
		}
		if e = meshCheck(s, st.Peers, localNets()); e != nil {
			return nil, e
		}
		if e = meshForward(s, true, j.Network); e != nil {
			return nil, e
		}
	default:
		return nil, Invalid
	}
	c := Change{ID: Token(), Timeout: q.Timeout, RequireSSH: q.RequireSSH, Status: "validated", Before: old, After: s, Deadline: time.Now().Unix() + 600}
	c.Digest = Hash(JSON(c))
	j.Change = c
	return j.view(), j.save()
}
func same(a, b Settings) bool {
	return a.Exit == b.Exit && a.AcceptDNS == b.AcceptDNS && a.AcceptRoutes == b.AcceptRoutes && strings.Join(a.Routes, ",") == strings.Join(b.Routes, ",")
}
func (j *Journal) rollback() error {
	c := &j.Change
	if !active(c.Status) {
		return Conflict
	}
	c.Status = "rolling_back"
	if j.save() != nil {
		return Offline
	}
	var e error
	if c.After.Kind == "performance" {
		e = j.applyPerformance(c.Before.Mode)
	} else if c.After.Kind == "address" {
		e = j.undoIP()
	} else if c.After.Kind == linkKind {
		e = j.switchLink(c.Before)
	} else if c.After.Kind == "network" {
		e = j.transition(c.After, c.Before, nil)
	} else if c.After.Kind == "proxy" {
		e = j.applyProxy(c.Before)
	} else {
		var now Settings
		now, e = prefs()
		if e == nil && !same(now, c.Before) {
			if same(now, c.After) {
				e = (Tailscale{}).Set(c.Before)
			} else {
				e = Conflict
			}
		}
		if e == nil {
			e = meshForward(j.Mesh, false, j.Network)
		}
		if e == nil && j.disablesMeshLink() {
			e = j.switchLink(j.Link)
		}
	}
	c.Status = "rolled_back"
	if e != nil {
		c.Status = "rollback_failed"
	}
	if j.save() != nil {
		return Offline
	}
	return e
}
func (j *Journal) change(q Request) (any, error) {
	c := &j.Change
	if q.ID == "" || q.ID != c.ID || q.Expected != j.Revision || q.Digest != c.Digest {
		return nil, Conflict
	}
	if q.Op == "rollback" {
		if c.Status == "validated" {
			c.Status = "rolled_back"
			return j.view(), j.save()
		}
		return j.viewAfter(j.rollback())
	}
	if time.Now().Unix() >= c.Deadline {
		return nil, Conflict
	}
	if q.Op == "confirm" && c.Status == "awaiting_confirm" {
		if q.ConnectedAt != 0 && q.ConnectedAt <= c.AppliedAt {
			return nil, errors.New("请重新建立管理连接")
		}
		if e := j.checkCandidate(true); e != nil {
			return nil, e
		}
		if time.Now().Unix() >= c.Deadline {
			return nil, Conflict
		}
		switch c.After.Kind {
		case "performance":
			j.Performance = c.After.Mode
		case "address":
			if e := j.commitIP(); e != nil {
				c.Reason = e.Error()
				if j.rollback() != nil {
					return nil, Offline
				}
				return nil, errors.New("固定地址写入失败，已回滚")
			}
		case "network":
			j.Network = c.After
		case "proxy":
			j.Proxy = c.After
		case linkKind:
			j.Link = c.After
		case "mesh":
			j.commitMesh()
		}
		j.Revision++
		c.Status = "committed"
		return j.view(), j.save()
	}
	if q.Op != "apply" || c.Status != "validated" {
		return nil, Conflict
	}
	info, e := os.Stat("/run/560-gateway/recovery")
	if e != nil || time.Since(info.ModTime()) > 12*time.Second {
		return nil, errors.New("恢复守护未就绪")
	}
	if c.After.Kind == linkKind && c.After.Enabled {
		checked, e := j.prepareLink(c.After)
		if e != nil || !slices.Equal(checked.Bindings, c.After.Bindings) {
			return nil, Conflict
		}
	}
	if c.After.Kind == "mesh" {
		st, e := (Tailscale{}).Status()
		if e != nil || st.Settings == nil || !same(*st.Settings, c.Before) || meshCheck(c.After, st.Peers, localNets()) != nil || meshForward(c.After, true, j.Network) != nil {
			return nil, Conflict
		}
	}
	if c.After.Kind == "proxy" && c.After.Enabled {
		if err := portsFree(c.After, c.Before); err != nil {
			return nil, err
		}
	}
	if err := c.capture(); err != nil {
		return nil, err
	}
	c.Status = "applying"
	if j.save() != nil {
		return nil, Offline
	}
	if c.After.Kind == "performance" {
		e = j.applyPerformance(c.After.Mode)
	} else if c.After.Kind == "address" {
		e = j.stageIP()
		c.IPAdded = e == nil && c.Before.LAN != c.After.LAN
	} else if c.After.Kind == linkKind {
		e = j.switchLink(c.After)
	} else if c.After.Kind == "network" {
		e = j.transition(c.Before, c.After, c)
	} else if c.After.Kind == "proxy" {
		e = j.applyProxy(c.After)
	} else {
		if e = meshForward(c.After, false, j.Network); e == nil {
			e = (Tailscale{}).Set(c.After)
		}
		if e == nil && j.disablesMeshLink() {
			e = j.switchLink(Settings{Kind: linkKind})
		}
	}
	if e == nil {
		e = j.checkCandidate(false)
	}
	if e != nil {
		c.Reason = e.Error()
		if j.rollback() != nil {
			return nil, errors.New("回滚失败，请在本机救援")
		}
		if c.After.Kind == "address" {
			return nil, errors.New("新地址不可用，已撤销。请检查地址占用和网卡配置")
		}
		return nil, errors.New("应用或健康检查失败，已回滚")
	}
	c.Status = "awaiting_confirm"
	c.AppliedAt = time.Now().UnixNano()
	if c.Timeout == 0 {
		c.Timeout = 120
	}
	c.Deadline = time.Now().Unix() + int64(c.Timeout)
	return j.view(), j.save()
}
func (j *Journal) viewAfter(e error) (any, error) { return j.view(), e }
func locked(fn func(*Journal) (any, error)) (any, error) {
	f, e := os.OpenFile(State+"/lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, Offline
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		return nil, Offline
	}
	var j Journal
	b, e := os.ReadFile(State + "/journal.json")
	if os.IsNotExist(e) {
		j.Secret = Token()
		if j.save() != nil {
			return nil, Offline
		}
	} else if e != nil || json.Unmarshal(b, &j) != nil || j.Secret == "" {
		return nil, errors.New("事务日志不可用，已停止变更")
	}
	return fn(&j)
}
func dispatch(q Request) (any, error) {
	if q.Op == "system/preflight" {
		var n Settings
		_, err := locked(func(j *Journal) (any, error) {
			n = j.Network
			return nil, nil
		})
		if err != nil {
			return nil, err
		}
		return preflight(n), nil
	}
	if q.Op == "system/safe-mode" && q.Confirm == "safe-mode" {
		return true, Recover(false, true)
	}
	if q.Op == "logs/services" {
		return serviceLogs()
	}
	if q.Op == "proxy/download" {
		var p Settings
		_, err := locked(func(j *Journal) (any, error) {
			if active(j.Change.Status) || !j.Proxy.Enabled {
				return nil, Conflict
			}
			p = j.Proxy
			return nil, nil
		})
		if err != nil {
			return nil, err
		}
		return measureDownload(p)
	}
	if q.Op == "proxy/batch" || q.Op == "delay" {
		var p Settings
		var key string
		_, e := locked(func(j *Journal) (any, error) { p = j.Proxy; key = j.Secret; return nil, nil })
		if e != nil {
			return nil, e
		}
		if q.Op == "delay" {
			q.Settings.Devices = []string{q.ID}
			v, err := batch(q, p, key)
			if err != nil {
				return nil, err
			}
			return v.([]Timing)[0], nil
		}
		return batch(q, p, key)
	}

	result, err := locked(func(j *Journal) (any, error) {
		if q.Op == "component/update" || q.Op == "component/restart" || q.Op == "plan" || q.Op == "apply" || q.Op == "restore" || q.Op == "mesh/connect" || q.Op == "mesh/disconnect" || q.Op == "mesh/logout" {
			for _, k := range []string{"mihomo", "tailscale"} {
				b, _ := Run(2, "systemctl", "is-active", "560-gateway-update@"+k+".service")
				if strings.TrimSpace(string(b)) == "activating" {
					return nil, Conflict
				}
			}
		}
		switch q.Op {
		case "system/hardware":
			return hardwareInfo(), nil
		case "system/address":
			return j.ipInfo(), nil
		case "address/state":
			return Map{"fixed": j.FixedIP, "id": j.Change.ID, "status": j.Change.Status}, nil
		case "status":
			return j.view(), nil
		case "plan":
			return j.plan(q)
		case "apply", "confirm", "rollback":
			return j.change(q)
		case "mesh/status", "mesh/peers":
			st, e := (Tailscale{}).Status()
			if e == nil {
				st.remoteSubnets(j.Network.CIDR)
				st.track()
			}
			return st, e
		case "mesh/diagnostics":
			return meshAction(q)
		case "mesh/connect", "mesh/logout", "mesh/disconnect":
			if active(j.Change.Status) {
				return nil, Conflict
			}
			if q.Op != "mesh/connect" {
				return j.stopMesh(q, Tailscale{}, j.withdrawMesh, meshAction)
			}
			if needsMesh(j.Mesh) {
				return nil, errors.New("请先撤回本机发布的子网和出口")
			}
			return meshAction(q)
		case "proxy/status", "proxy/groups", "proxy/traffic", "select":
			s := j.Proxy
			if j.Change.Status == "awaiting_confirm" && j.Change.After.Kind == "proxy" {
				s = j.Change.After
			}
			return proxyAPI(q, s, j.Secret)
		case "components":
			return versions(), nil
		case "component/restart", "component/update":
			return j.service(q)
		case "backup":
			return j.backup(q)
		case "restore":
			return j.restore(q)
		}
		return nil, Invalid
	})
	if err == nil && q.Op == "component/update" {
		return waitUpdate(q)
	}
	return result, err
}
func groupRead(path, group string) error {
	g, e := user.LookupGroup(group)
	if e != nil {
		return e
	}
	gid, e := strconv.Atoi(g.Gid)
	if e != nil {
		return e
	}
	if e = os.Chown(path, 0, gid); e != nil {
		return e
	}
	return os.Chmod(path, 0640)
}
func serve(c *net.UnixConn, uid uint32) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(110 * time.Second))
	raw, e := c.SyscallConn()
	if e != nil {
		return
	}
	ok := false
	raw.Control(func(fd uintptr) {
		p, e := syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		ok = e == nil && (p.Uid == 0 || p.Uid == uid)
	})
	if !ok {
		return
	}
	var q Request
	d := json.NewDecoder(io.LimitReader(c, 4<<20))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil {
		return
	}
	if q.Op == "component/update" {
		c.SetDeadline(time.Now().Add(355 * time.Second))
	}
	data, e := dispatch(q)
	r := Response{Data: data}
	if e != nil {
		r.Error = e.Error()
		r.Data = nil
	}
	json.NewEncoder(c).Encode(r)
}
func Agent() error {
	u, e := user.Lookup("gw560")
	if e != nil {
		return e
	}
	uid, e := strconv.Atoi(u.Uid)
	if e != nil {
		return e
	}
	os.Remove(Socket)
	l, e := net.ListenUnix("unix", &net.UnixAddr{Name: Socket, Net: "unix"})
	if e != nil {
		return e
	}
	defer l.Close()
	if groupRead(Socket, "gw560") != nil || os.Chmod(Socket, 0660) != nil {
		return Offline
	}
	slots := make(chan bool, 8)
	for {
		c, e := l.AcceptUnix()
		if e != nil {
			return e
		}
		select {
		case slots <- true:
			go func() { defer func() { <-slots }(); serve(c, uint32(uid)) }()
		default:
			c.Close()
		}
	}
}
func Recover(startup, safe bool) error {
	_, e := locked(func(j *Journal) (any, error) {
		c := j.Change
		if startup {
			if e := syncLight(j.Performance); e != nil {
				return nil, e
			}
		}
		if active(c.Status) && (startup || safe || c.Status == "applying" || c.Status == "rolling_back" || c.Status == "awaiting_confirm" && time.Now().Unix() >= c.Deadline) {
			if err := j.rollback(); err != nil || !safe && !startup {
				return nil, err
			}
		}
		if !startup && !safe && j.Change.Status == "awaiting_confirm" {
			return nil, j.checkPending()
		}
		if safe && j.Link.Enabled {
			if e := linkInstall(Settings{}, false, false); e != nil {
				return nil, e
			}
			j.Link = Settings{}
			j.Revision++
			j.Change = Change{}
			if e := j.save(); e != nil {
				return nil, e
			}
		}
		if safe && needsMesh(j.Mesh) {
			if e := meshForward(Settings{}, false); e != nil {
				return nil, e
			}
			j.Mesh = Settings{}
			j.Revision++
			j.Change = Change{}
			if j.save() != nil {
				return nil, Offline
			}
		}
		if safe && j.Network.Enabled {
			l, e := loadLease()
			if e != nil {
				return nil, e
			}
			if e = l.clear(); e != nil {
				return nil, e
			}
			j.Network.Enabled = false
			j.Change = Change{}
			j.Revision++
			if e = j.save(); e != nil {
				return nil, e
			}
		}
		if safe && j.Proxy.Enabled {
			if e := startProxy(Settings{}, j.Secret); e != nil {
				return nil, e
			}
			j.Proxy.Enabled = false
			j.Revision++
			j.Change = Change{}
			return nil, j.save()
		}
		if !startup && !safe && !active(j.Change.Status) && j.Network.Enabled {
			// The LAN or its IPv6 prefix may first appear after startup.
			l, err := loadLease()
			if err != nil {
				return nil, err
			}
			if (l.Owner == "" || l.Applied == "") && validDevices(j.Network) && time.Now().Unix()-l.LastRepair >= 90 {
				l.LastRepair = time.Now().Unix()
				l.Boot = boot()
				if err = l.save(); err != nil {
					return nil, err
				}
				startup = true
			}
		}
		if startup {
			var startErr error
			if j.Network.Enabled && j.Network.WorkMode == "tun" {
				l, err := loadLease()
				if err != nil {
					return nil, err
				}
				if l.Owner == "" {
					l.Owner = Token()[:16]
					l.Boot = boot()
					l.Interface = j.Network.Interface
				}
				if err = l.ensureTun(false); err != nil {
					return nil, err
				}
			}
			if j.Proxy.Enabled {
				startErr = j.start(j.Proxy)
			}
			if j.Network.Enabled {
				l, e := loadLease()
				if e != nil {
					return nil, e
				}
				ok := !j.Network.Transparent || startErr == nil && j.healthy()
				rules, e := l.prepare(j.Network, ok)
				if e != nil {
					return nil, e
				}
				if e = l.install(j.Network, rules, ok); e != nil {
					return nil, e
				}
			}
			if startErr != nil {
				return nil, startErr
			}
		}
		if !safe && !active(j.Change.Status) && needsMesh(j.Mesh) && exists("/etc/560-gateway/manage-mesh") {
			if prev, e := prefs(); e == nil && same(prev, j.Mesh) {
				if e = meshForward(j.Mesh, false, j.Network); e != nil {
					println("组网转发未就绪")
				}
			}
		}
		if e := j.monitorLink(); e != nil {
			println("Mesh 出口联动检查失败，请核对网关规则")
		}
		if err := j.observePool(); err != nil {
			return nil, err
		}
		return nil, j.monitor()
	})
	return e
}
func Watch() error {
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
	defer signal.Stop(stop)
	var ra raPublisher
	defer ra.update(raRouter{}, "")
	if e := Recover(true, false); e != nil {
		println("启动恢复未完成，请核对服务和规则所有权")
	}
	for {
		e := Recover(false, false)
		ra.check(e)
		if e == nil {
			if e = Atomic("/run/560-gateway/recovery", []byte("ready")); e != nil {
				return e
			}
		}
		select {
		case <-stop:
			return nil
		case <-time.After(3 * time.Second):
		}
	}
}

func (j *Journal) start(s Settings) error {
	return startProxy(s.withIngress(j.Network, j.Link), j.Secret)
}
func runtimeView() Map {
	l, e := loadLease()
	return Map{"ipv6Announcement": raStatus(), "degraded": l.Degraded, "owned": e == nil && l.Owner != "", "dns": l.DNS, "dnsFailed": l.DNSFailed, "lastProbe": l.LastProbe, "trustedDNS": l.Trusted}
}
