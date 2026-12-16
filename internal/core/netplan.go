package core

import (
	"errors"
	"gopkg.in/yaml.v3"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

const netplanMode = "Netplan · networkd"

func readNetworkFile(file string) (string, error) {
	real, e := filepath.EvalSymlinks(file)
	if e != nil || real != file {
		return "", unsupportedIP
	}
	st, e := os.Stat(file)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 1<<20 || st.Mode().Perm()&0022 != 0 {
		return "", unsupportedIP
	}
	b, e := os.ReadFile(file)
	if e != nil || strings.Contains(strings.ToLower(string(b)), "cloud-init") {
		return "", unsupportedIP
	}
	return string(b), nil
}
func networkdProfile(p ipProfile, file string) (ipProfile, error) {
	p.Mode = "networkd"
	p.File = file
	if strings.HasPrefix(file, "/run/systemd/network/10-netplan-") && strings.HasSuffix(file, ".network") {
		p.Mode = netplanMode
		p.UUID = strings.TrimSuffix(strings.TrimPrefix(file, "/run/systemd/network/10-netplan-"), ".network")
		files, _ := filepath.Glob("/etc/netplan/*.yaml")
		if len(files) != 1 {
			return p, errors.New("仅支持单文件 Netplan 配置")
		}
		for _, dir := range []string{"/lib/netplan", "/run/netplan"} {
			if others, _ := filepath.Glob(dir + "/*.yaml"); len(others) > 0 {
				return p, unsupportedIP
			}
		}
		p.File = files[0]
	} else if filepath.Dir(file) != "/etc/systemd/network" || !strings.HasSuffix(file, ".network") {
		return p, unsupportedIP
	}
	for _, d := range []string{"/etc", "/run", "/usr/lib"} {
		if drop, _ := filepath.Glob(d + "/systemd/network/" + filepath.Base(file) + ".d/*.conf"); len(drop) > 0 {
			return p, unsupportedIP
		}
	}
	raw, e := readNetworkFile(p.File)
	if e != nil {
		return p, e
	}
	p.OriginalText = raw
	p.Resolver = systemDNS()
	if p.Mode == netplanMode {
		_, e = p.editPlan(p.LAN)
	} else {
		_, e = p.editNetworkd(p.LAN)
	}
	return p, e
}
func nodeAt(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
func putNode(n *yaml.Node, k string, v any) {
	var x yaml.Node
	_ = x.Encode(v)
	if old := nodeAt(n, k); old != nil {
		*old = x
		return
	}
	n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, &x)
}
func scalar(n *yaml.Node, k string) string {
	if x := nodeAt(n, k); x != nil {
		return x.Value
	}
	return ""
}
func (p *ipProfile) editPlan(ip string) (string, error) {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(p.OriginalText), &doc) != nil || len(doc.Content) != 1 {
		return "", unsupportedIP
	}
	network := nodeAt(doc.Content[0], "network")
	eth := nodeAt(network, "ethernets")
	n := nodeAt(eth, p.UUID)
	if n == nil || n.Kind != yaml.MappingNode || nodeAt(n, "set-name") != nil || nodeAt(n, "routing-policy") != nil {
		return "", unsupportedIP
	}
	match := nodeAt(n, "match")
	if match != nil {
		name := scalar(match, "name")
		if ok, _ := filepath.Match(name, p.Interface); !ok || len(match.Content) != 2 {
			return "", unsupportedIP
		}
		if name != p.Interface {
			// The stock OneCloud profile also covers future USB NICs. Keep that default intact.
			key := "00-gw560-" + p.Interface
			if nodeAt(eth, key) != nil || key >= p.UUID || !strings.HasPrefix(p.UUID, "all-") {
				return "", unsupportedIP
			}
			buf, e := yaml.Marshal(n)
			if e != nil {
				return "", unsupportedIP
			}
			var clone yaml.Node
			if yaml.Unmarshal(buf, &clone) != nil {
				return "", unsupportedIP
			}
			n = clone.Content[0]
			putNode(n, "match", map[string]string{"name": p.Interface})
			eth.Content = append(eth.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, n)
		}
	} else if p.UUID != p.Interface {
		return "", unsupportedIP
	}
	dynamic := false
	if x := nodeAt(n, "dhcp4"); x != nil && x.Decode(&dynamic) != nil {
		return "", unsupportedIP
	}
	addrs := nodeAt(n, "addresses")
	if addrs != nil && addrs.Kind != yaml.SequenceNode {
		return "", unsupportedIP
	}
	found := false
	if addrs != nil {
		for _, x := range addrs.Content {
			addr, e := netip.ParsePrefix(x.Value)
			if e != nil {
				return "", unsupportedIP
			}
			if addr.Addr().Is6() {
				continue
			}
			if found || dynamic || x.Value != p.addr(p.LAN) {
				return "", unsupportedIP
			}
			x.Value = p.addr(ip)
			found = true
		}
	}
	p.Edit = "固定"
	if dynamic {
		p.Edit = "DHCP"
		if nodeAt(n, "routes") != nil || nodeAt(n, "gateway4") != nil || nodeAt(n, "dhcp4-overrides") != nil {
			return "", unsupportedIP
		}
		putNode(n, "dhcp4", false)
		if addrs == nil {
			putNode(n, "addresses", []string{p.addr(ip)})
		} else {
			addrs.Content = append(addrs.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: p.addr(ip)})
		}
		putNode(n, "routes", []map[string]string{{"to": "default", "via": p.Router}})
		ns := nodeAt(n, "nameservers")
		if ns == nil {
			putNode(n, "nameservers", map[string]any{})
			ns = nodeAt(n, "nameservers")
		}
		if ns.Kind != yaml.MappingNode {
			return "", unsupportedIP
		}
		if v := nodeAt(ns, "addresses"); v == nil || len(v.Content) == 0 {
			if p.Resolver == "" {
				return "", errors.New("无法识别 DHCP DNS")
			}
			putNode(ns, "addresses", strings.Fields(p.Resolver))
		}
	} else {
		gw := scalar(n, "gateway4")
		if routes := nodeAt(n, "routes"); routes != nil {
			for _, r := range routes.Content {
				to := scalar(r, "to")
				if to == "default" || to == "0.0.0.0/0" {
					gw = scalar(r, "via")
				}
			}
		}
		if !found || gw != p.Router {
			return "", unsupportedIP
		}
		p.Resolver = ""
	}
	b, e := yaml.Marshal(&doc)
	return string(b), e
}
func (p *ipProfile) editNetworkd(ip string) (string, error) {
	lines := strings.Split(p.OriginalText, "\n")
	section := ""
	matched, addr, gw, dhcp := false, false, false, false
	p.Edit = "固定"
	for i, line := range lines {
		s := strings.TrimSpace(line)
		if strings.HasPrefix(s, "[") {
			section = s
			if s != "[Match]" && s != "[Network]" && s != "[Link]" {
				return "", unsupportedIP
			}
			continue
		}
		k, v, ok := strings.Cut(s, "=")
		if !ok || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
			continue
		}
		if section == "[Match]" && k == "Name" {
			matched = v == p.Interface
		}
		if section != "[Network]" {
			continue
		}
		switch k {
		case "DHCP":
			if v == "yes" || v == "ipv4" || v == "true" {
				if dhcp || p.Resolver == "" {
					return "", unsupportedIP
				}
				dhcp = true
				p.Edit = "DHCP"
				mode := "ipv6"
				if v == "ipv4" {
					mode = "no"
				}
				lines[i] = "DHCP=" + mode + "\nAddress=" + p.addr(ip) + "\nGateway=" + p.Router + "\nDNS=" + p.Resolver
			}
		case "Address":
			if strings.Contains(v, ":") {
				continue
			}
			if addr || v != p.addr(p.LAN) {
				return "", unsupportedIP
			}
			lines[i] = "Address=" + p.addr(ip)
			addr = true
		case "Gateway":
			if strings.Contains(v, ":") {
				continue
			}
			if gw || v != p.Router {
				return "", unsupportedIP
			}
			gw = true
		}
	}
	if !matched || !(dhcp && !addr && !gw || !dhcp && addr && gw) {
		return "", unsupportedIP
	}
	if !dhcp {
		p.Resolver = ""
	}
	return strings.Join(lines, "\n"), nil
}
func (p ipProfile) validatePlan(next, ip string) error {
	root, e := os.MkdirTemp("", "gw-netplan-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(root)
	dir := root + "/etc/netplan"
	if os.MkdirAll(dir, 0700) != nil || os.WriteFile(dir+"/"+filepath.Base(p.File), []byte(next), 0600) != nil {
		return Offline
	}
	if _, e = Run(8, "netplan", "generate", "--root-dir", root); e != nil {
		return errors.New("Netplan 配置校验失败")
	}
	files, _ := filepath.Glob(root + "/run/systemd/network/*-netplan-*.network")
	for _, f := range files {
		data := readTrim(f)
		if strings.Contains(data, "\nName="+p.Interface+"\n") && strings.Contains(data, "\nAddress="+p.addr(ip)+"\n") && strings.Contains("\n"+data+"\n", "\nGateway="+p.Router+"\n") {
			return nil
		}
	}
	return unsupportedIP
}
