package core

import (
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var unsupportedIP = errors.New("无法安全识别配置，请核对默认网关、单 IPv4 和网卡管理服务")

type ipProfile struct {
	Settings
	File, OriginalText, Method, UUID, DNS string
	NMAddresses, NMGateway                string
}

func (p ipProfile) addr(ip string) string { return ip + "/" + strings.Split(p.CIDR, "/")[1] }
func (p ipProfile) fingerprint() string   { return Hash(JSON(p)) }

func hostAllowed(prefix netip.Prefix, ip netip.Addr, router string) bool {
	return ip.Is4() && ip.IsPrivate() && prefix.Contains(ip) && ip != prefix.Masked().Addr() && prefix.Contains(ip.Next()) && ip.String() != router
}
func systemDNS() string {
	var list []string
	for _, file := range []string{"/etc/resolv.conf", "/run/systemd/resolve/resolv.conf"} {
		for _, line := range strings.Split(readTrim(file), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 || f[0] != "nameserver" {
				continue
			}
			a, e := netip.ParseAddr(f[1])
			if e == nil && a.Is4() && !localIP(a) && !a.IsLoopback() && !a.IsUnspecified() {
				list = append(list, a.String())
			}
		}
		if len(list) > 0 {
			break
		}
	}
	return strings.Join(list, " ")
}
func detectProfile(alias string) (ipProfile, error) {
	var p ipProfile
	routes, e := ipJSON("route", "show", "default", "table", "main")
	if e != nil || len(routes) != 1 {
		return p, unsupportedIP
	}
	p.Interface = routes[0].Dev
	p.Router = routes[0].Gateway
	p.Kind = "address"
	iface, e := net.InterfaceByName(p.Interface)
	if e != nil || !regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,14}$").MatchString(p.Interface) || len(iface.HardwareAddr) != 6 || iface.Flags&net.FlagUp == 0 {
		return p, unsupportedIP
	}
	addrs, _ := iface.Addrs()
	for _, a := range addrs {
		pref, e := netip.ParsePrefix(a.String())
		if e != nil || !pref.Addr().Is4() || pref.Addr().String() == alias {
			continue
		}
		router, _ := netip.ParseAddr(p.Router)
		if p.LAN != "" || pref.Bits() < 8 || pref.Bits() > 30 || !hostAllowed(pref, pref.Addr(), p.Router) || !hostAllowed(pref, router, "") {
			return p, unsupportedIP
		}
		p.LAN = pref.Addr().String()
		p.CIDR = pref.Masked().String()
	}
	if p.LAN == "" {
		return p, unsupportedIP
	}
	b, _ := Run(3, "networkctl", "status", "--no-pager", p.Interface)
	networkFile := regexp.MustCompile("(?m)Network File: (/[^\\n]+)").FindSubmatch(b)
	if path := field(readTrim("/run/systemd/netif/links/"+strconv.Itoa(iface.Index)), "NETWORK_FILE"); strings.HasPrefix(path, "/") {
		networkFile = [][]byte{nil, []byte(path)}
	}
	uuid, _ := Run(3, "nmcli", "-g", "GENERAL.CON-UUID", "device", "show", p.Interface)
	p.UUID = strings.TrimSpace(string(uuid))
	_, iferr := Run(3, "ifquery", p.Interface)
	nm := regexp.MustCompile("^[a-fA-F0-9-]{36}$").MatchString(p.UUID)
	if len(networkFile) == 2 {
		if nm || iferr == nil {
			return p, unsupportedIP
		}
		return networkdProfile(p, strings.TrimSpace(string(networkFile[1])))
	}
	if nm {
		auto, err := Run(3, "nmcli", "-g", "connection.autoconnect", "connection", "show", "uuid", p.UUID)
		if err != nil || strings.TrimSpace(string(auto)) != "yes" {
			return p, errors.New("请先启用 NetworkManager 自动连接")
		}
		if iferr == nil {
			return p, unsupportedIP
		}
		p.Mode = "NetworkManager"
		for _, field := range []string{"ipv4.method", "ipv4.addresses", "ipv4.gateway", "ipv4.dns"} {
			v, err := Run(3, "nmcli", "-g", field, "connection", "show", "uuid", p.UUID)
			if err != nil {
				return p, unsupportedIP
			}
			val := strings.TrimSpace(string(v))
			switch field {
			case "ipv4.method":
				p.Method = val
			case "ipv4.addresses":
				p.NMAddresses = val
			case "ipv4.gateway":
				p.NMGateway = val
			case "ipv4.dns":
				p.DNS = val
			}
		}
		if !(p.Method == "auto" && p.NMAddresses == "" && p.NMGateway == "" || p.Method == "manual" && p.NMAddresses == p.addr(p.LAN) && p.NMGateway == p.Router) {
			return p, unsupportedIP
		}
		p.Edit = "固定"
		if p.Method == "auto" {
			p.Edit = "DHCP"
			if p.DNS == "" {
				v, _ := Run(3, "nmcli", "-g", "IP4.DNS", "device", "show", p.Interface)
				p.Resolver = strings.Join(strings.Fields(string(v)), ",")
			}
		}
	} else {
		if iferr != nil {
			return p, unsupportedIP
		}
		p.Mode = "ifupdown"
		main := "/etc/network/interfaces"
		autostart := false
		files, _ := filepath.Glob(main + ".d/*")
		for _, name := range append(files, main) {
			real, err := filepath.EvalSymlinks(name)
			if err != nil || real != name {
				continue
			}
			st, err := os.Stat(name)
			if err != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 || st.Mode().Perm()&0022 != 0 {
				continue
			}
			raw, err := os.ReadFile(name)
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(raw), "\n") {
				f := strings.Fields(line)
				if len(f) > 1 && (f[0] == "auto" || f[0] == "allow-auto" || f[0] == "allow-hotplug") {
					for _, dev := range f[1:] {
						if dev == p.Interface {
							autostart = true
						}
					}
				}
				if len(f) >= 4 && f[0] == "iface" && f[1] == p.Interface && f[2] == "inet" {
					if p.File != "" || len(f) != 4 {
						return p, unsupportedIP
					}
					if strings.Contains(strings.ToLower(string(raw)), "cloud-init") {
						return p, errors.New("此网卡由 cloud-init 管理")
					}
					p.File = name
					p.OriginalText = string(raw)
					p.Method = f[3]
				}
			}
		}
		p.Edit = "固定"
		if !autostart {
			return p, errors.New("未检测到网卡开机自动启动配置")
		}
		if p.Method == "dhcp" {
			p.Edit = "DHCP"
			p.Resolver = systemDNS()
		}
		if _, err := p.render(p.LAN); err != nil {
			return p, err
		}
	}
	if p.Edit == "DHCP" && p.Resolver == "" && p.DNS == "" {
		return p, errors.New("无法获取 DHCP DNS，请先配置固定 DNS")
	}
	return p, nil
}

// Keep hooks, IPv6 and unrelated stanzas byte-for-byte.
func (p ipProfile) render(target string) (string, error) {
	if p.Mode == netplanMode {
		return p.editPlan(target)
	}
	if p.Mode == "networkd" {
		return p.editNetworkd(target)
	}
	lines := strings.Split(p.OriginalText, "\n")
	active, found, gw := false, false, false
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		switch f[0] {
		case "iface", "auto", "allow-hotplug", "mapping", "source", "source-directory", "allow-auto":
			active = len(f) == 4 && f[0] == "iface" && f[1] == p.Interface && f[2] == "inet"
			if active {
				if found {
					return "", unsupportedIP
				}
				if f[3] == "dhcp" {
					lines[i] = "iface " + p.Interface + " inet static\n    address " + p.addr(target) + "\n    gateway " + p.Router + "\n    dns-nameservers " + p.Resolver
					found = true
					gw = true
				} else if f[3] != "static" {
					return "", unsupportedIP
				}
			}
			continue
		}
		if !active {
			continue
		}
		if p.Method == "dhcp" {
			return "", unsupportedIP
		}
		switch f[0] {
		case "address":
			if found || len(f) != 2 || (f[1] != p.LAN && f[1] != p.addr(p.LAN)) {
				return "", unsupportedIP
			}
			found = true
			lines[i] = strings.Replace(line, p.LAN, target, 1)
		case "gateway":
			if gw || len(f) != 2 || f[1] != p.Router {
				return "", unsupportedIP
			}
			gw = true
		default:
			if strings.Contains(line, p.LAN) {
				return "", unsupportedIP
			}
		}
	}
	if !found || !gw {
		return "", unsupportedIP
	}
	return strings.Join(lines, "\n"), nil
}
func (j *Journal) addressPlan(input Settings) (Settings, Settings, error) {
	p, e := detectProfile("")
	if e != nil {
		return Settings{}, Settings{}, e
	}
	before := p.Settings
	target, e := netip.ParseAddr(input.LAN)
	if e != nil || !hostAllowed(netip.MustParsePrefix(p.CIDR), target, p.Router) || input.Interface != p.Interface || input.Original != p.LAN || input.LAN == p.LAN && p.Edit != "DHCP" || input.LAN != p.LAN && localIP(target) {
		return before, Settings{}, Invalid
	}
	if j.Proxy.LAN == p.LAN || j.Network.Enabled && j.Network.Interface == p.Interface && j.Network.LAN != p.LAN {
		return before, Settings{}, errors.New("请先解除冲突的代理或网关绑定")
	}
	for _, ip := range j.Network.Devices {
		if ip == input.LAN {
			return before, Settings{}, Conflict
		}
	}
	for _, d := range j.Network.Clients {
		if d.IP == input.LAN {
			return before, Settings{}, Conflict
		}
	}
	after := before
	after.LAN = input.LAN
	after.Edit = "固定"
	after.Original = p.fingerprint()
	return before, after, nil
}
func (j *Journal) stageIP() error {
	c := &j.Change
	p, e := detectProfile("")
	if e != nil || p.fingerprint() != c.After.Original {
		return Conflict
	}
	if p.LAN == c.After.LAN {
		return nil
	}
	// Let the kernel resolve the neighbour without requiring CAP_NET_RAW.
	conn, e := net.DialTimeout("udp4", net.JoinHostPort(c.After.LAN, "9"), time.Second)
	if e != nil {
		return Conflict
	}
	_, e = conn.Write([]byte{0})
	conn.Close()
	if e != nil {
		return Conflict
	}
	for i := 0; i < 12; i++ {
		time.Sleep(400 * time.Millisecond)
		rows, e := ipJSON("neigh", "show", "to", c.After.LAN, "dev", p.Interface)
		if e != nil || len(rows) != 1 || len(rows[0].State) != 1 {
			return Conflict
		}
		switch rows[0].State[0] {
		case "INCOMPLETE":
			continue
		case "FAILED":
			if localIP(netip.MustParseAddr(c.After.LAN)) {
				return Conflict
			}
			_, e = Run(4, "ip", "-4", "addr", "add", p.addr(c.After.LAN), "dev", p.Interface, "noprefixroute", "label", ipLabel(p.Interface))
			return e
		default:
			return errors.New("地址已占用")
		}
	}
	return Conflict
}

func ipLabel(dev string) string {
	if len(dev) > 12 {
		return dev
	}
	return dev + ":gw"
}
func (p ipProfile) write(ip string, restore bool) error {
	if p.Mode == "NetworkManager" {
		method, addresses, gateway, dns := "manual", p.addr(ip), p.Router, p.DNS
		if dns == "" {
			dns = p.Resolver
		}
		if restore {
			method, addresses, gateway, dns = p.Method, p.NMAddresses, p.NMGateway, p.DNS
		}
		_, e := Run(10, "nmcli", "connection", "modify", "uuid", p.UUID, "ipv4.method", method, "ipv4.addresses", addresses, "ipv4.gateway", gateway, "ipv4.dns", dns)
		return e
	}
	next, e := p.render(ip)
	if e != nil {
		return e
	}
	actual, e := os.ReadFile(p.File)
	if e != nil {
		return e
	}
	prev := p.OriginalText
	if restore {
		next, prev = prev, next
	}
	if string(actual) == next {
		return nil
	}
	if string(actual) != prev {
		return Conflict
	}
	st, e := os.Stat(p.File)
	if e != nil {
		return e
	}
	if real, err := filepath.EvalSymlinks(p.File); err != nil || real != p.File {
		return Conflict
	}
	if !restore && p.Mode == netplanMode {
		if e = p.validatePlan(next, ip); e != nil {
			return e
		}
	}
	if e = Atomic(p.File, []byte(next)); e != nil {
		return e
	}
	if e = os.Chmod(p.File, st.Mode().Perm()); e != nil {
		return e
	}
	if !restore && p.Mode == "ifupdown" {
		v, err := Run(3, "ifquery", p.Interface)
		if err != nil || !strings.Contains(string(v), "address: "+ip+"\n") {
			return Conflict
		}
	}
	return nil
}

type ipBackup struct {
	ID      string
	Profile ipProfile
}

const ipBackupFile = State + "/ip-backup.json"

func (j *Journal) movedLAN() Settings {
	n := j.Network
	if n.Interface == j.Change.Before.Interface && n.LAN == j.Change.Before.LAN {
		n.LAN = j.Change.After.LAN
	}
	return n
}
func (j *Journal) commitIP() error {
	c := j.Change
	alias := c.After.LAN
	if alias == c.Before.LAN {
		alias = ""
	}
	p, e := detectProfile(alias)
	if e != nil || p.fingerprint() != c.After.Original || !localIP(netip.MustParseAddr(c.After.LAN)) {
		return Conflict
	}
	if e = Atomic(ipBackupFile, JSON(ipBackup{c.ID, p})); e != nil {
		return e
	}
	n := j.movedLAN()
	if n.Enabled && n.LAN != j.Network.LAN {
		if e = j.transition(j.Network, n, nil); e != nil {
			return e
		}
	}
	if n.Enabled && n.LAN != j.Network.LAN {
		prior := j.Network
		j.Network = n
		e = j.checkCandidate(false)
		j.Network = prior
		if e != nil {
			return e
		}
	}
	if e = p.write(c.After.LAN, false); e != nil {
		return e
	}
	j.Network = n
	j.FixedIP = c.After.LAN
	return nil
}
func (j *Journal) undoIP() error {
	c := j.Change
	var b ipBackup
	if raw, e := os.ReadFile(ipBackupFile); e == nil && json.Unmarshal(raw, &b) == nil && b.ID == c.ID {
		if b.Profile.fingerprint() != c.After.Original {
			return Conflict
		}
		if e = b.Profile.write(c.After.LAN, true); e != nil {
			return e
		}
		n := j.movedLAN()
		if n.Enabled && n.LAN != j.Network.LAN {
			if e := j.transition(n, j.Network, nil); e != nil {
				return e
			}
		}
	}
	if c.Before.LAN == c.After.LAN || !localIP(netip.MustParseAddr(c.After.LAN)) {
		return nil
	}
	if !localIP(netip.MustParseAddr(c.Before.LAN)) {
		return Conflict
	}
	if !c.IPAdded {
		return nil
	}
	_, e := Run(4, "ip", "-4", "addr", "del", (ipProfile{Settings: c.After}).addr(c.After.LAN), "dev", c.After.Interface)
	return e
}
func (j *Journal) ipInfo() Map {
	p, e := detectProfile("")
	msg := ""
	if e != nil {
		msg = e.Error()
	}
	if j.FixedIP != "" && localIP(netip.MustParseAddr(j.FixedIP)) && e != nil {
		msg = "固定地址已生效，重启后释放旧地址"
		p.LAN = j.FixedIP
		p.Edit = "固定"
	}
	return Map{"address": p.LAN, "network": p.CIDR, "interface": p.Interface, "gateway": p.Router, "manager": p.Mode, "method": p.Edit, "reason": msg}
}
