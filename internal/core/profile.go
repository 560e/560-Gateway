package core

import (
	"errors"
	"gopkg.in/yaml.v3"
	"strings"
)

// Resolve only provider URLs separately registered by the local administrator.
// Neither provider paths nor its controller, files, routing or scripts are inherited.
func Resolve(input string, approved map[string]bool) (string, error) {
	grants := map[string]Grant{}
	for k, ok := range approved {
		if ok {
			grants[k] = Grant{}
		}
	}
	return ResolveGranted(input, grants)
}
func ResolveGranted(input string, approved map[string]Grant) (string, error) {
	if links := vlessText(input); links != "" {
		return vlessYAML(links)
	}
	if !strings.Contains(input, "proxy-providers") {
		_, e := Parse(input)
		return input, e
	}
	var tree yaml.Node
	count := 0
	if len(input) > Max || yaml.Unmarshal([]byte(input), &tree) != nil || !validNode(&tree, 0, &count) || len(tree.Content) != 1 {
		return "", Invalid
	}
	var source struct {
		Profile   `yaml:",inline"`
		Providers map[string]struct{ Type, URL string } `yaml:"proxy-providers"`
	}
	if tree.Decode(&source) != nil || len(source.Providers) == 0 || len(source.Providers) > 4 {
		return "", Invalid
	}
	groups := map[string][]string{}
	for name, provider := range source.Providers {
		grant, ok := approved[provider.URL]
		if !nameOK(name) || provider.Type != "http" || !ok {
			return "", errors.New("请先将每个 HTTPS provider 的地址登记为独立启用的订阅")
		}
		b, e := grant.download(provider.URL)
		if e != nil {
			return "", e
		}
		p, e := Parse(b)
		if e != nil || len(p.Proxies) == 0 {
			return "", Invalid
		}
		for _, n := range p.Proxies {
			groups[name] = append(groups[name], n.Name)
			source.Proxies = append(source.Proxies, n)
		}
	}
	for j, g := range source.Groups {
		for _, ref := range g.Use {
			if len(groups[ref]) == 0 {
				return "", Invalid
			}
			source.Groups[j].Proxies = append(source.Groups[j].Proxies, groups[ref]...)
		}
		source.Groups[j].Use = nil
	}
	b, e := yaml.Marshal(source.Profile)
	if e != nil {
		return "", Invalid
	}
	_, e = Parse(string(b))
	return string(b), e
}
func FetchApproved(s string, approved map[string]bool) (string, error) {
	b, e := (Grant{}).download(s)
	if e != nil {
		return "", e
	}
	return Resolve(b, approved)
}
func FetchGranted(s string, grants map[string]Grant) (string, error) {
	if IsVLESS(s) {
		return vlessYAML(s)
	}
	g, ok := grants[s]
	if !ok {
		return "", Conflict
	}
	raw, e := g.download(s)
	if e != nil {
		return "", e
	}
	return ResolveGranted(raw, grants)
}
func Fetch(s string) (string, error) { return FetchApproved(s, nil) }
func editProfile(old, edit Settings) (Settings, error) {
	p := Profile{}
	if old.YAML != "" {
		var e error
		p, e = Parse(old.YAML)
		if e != nil {
			return old, e
		}
	}
	switch edit.Edit {
	case "subscription":
		old.YAML = edit.YAML
		old.Kind = "proxy"
		old.Enabled = true
		if old.Mode == "" {
			old.Mode = "rule"
		}
		if old.Port == 0 {
			old.Port = 7890
		}
		return old, nil
	case "rules":
		if len(edit.Rules) == 0 {
			return old, Invalid
		}
		p.Rules = edit.Rules
	case "node":
		n := edit.Item
		if edit.Original == "" {
			p.Proxies = append(p.Proxies, n)
		} else {
			found := false
			for i, prev := range p.Proxies {
				if prev.Name == edit.Original {
					if n.Name != prev.Name {
						return old, Invalid
					}
					if n.Type == prev.Type {
						if n.Server == "" {
							n.Server = prev.Server
						}
						if n.Password == "" {
							n.Password = prev.Password
						}
						if n.Username == "" {
							n.Username = prev.Username
						}
						if n.UUID == "" {
							n.UUID = prev.UUID
						}
						if n.Cipher == "" {
							n.Cipher = prev.Cipher
						}
						if n.SNI == "" {
							n.SNI = prev.SNI
						}
						// The basic editor doesn't expose the imported TLS / Reality options.
						n.Flow, n.Fingerprint, n.ALPN, n.Reality = prev.Flow, prev.Fingerprint, prev.ALPN, prev.Reality
						if !edit.TransportEdit {
							n.TLS = prev.TLS
							n.UDP = prev.UDP
							n.Network = prev.Network
							n.WS = prev.WS
							n.GRPC = prev.GRPC
							n.Servername = prev.Servername
							n.AlterID = prev.AlterID
						} else {
							if n.Servername == "" {
								n.Servername = prev.Servername
							}
							if n.Network == "ws" && n.WS == nil {
								n.WS = prev.WS
							}
							if n.Network == "grpc" && n.GRPC == nil {
								n.GRPC = prev.GRPC
							}
						}
					}
					p.Proxies[i] = n
					found = true
				}
			}
			if !found {
				return old, Invalid
			}
		}
	case "delete":
		found := false
		for i, n := range p.Proxies {
			if n.Name == edit.Original {
				p.Proxies = append(p.Proxies[:i], p.Proxies[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return old, Invalid
		}
	case "auto":
		if !nameOK(edit.Original) || len(edit.Devices) < 2 {
			return old, Invalid
		}
		group := Group{Name: edit.Original, Type: "url-test", Proxies: edit.Devices}
		found := false
		for i, g := range p.Groups {
			if g.Name == group.Name {
				if g.Type != "url-test" {
					return old, Conflict
				}
				p.Groups[i] = group
				found = true
			}
		}
		if !found {
			p.Groups = append(p.Groups, group)
		}
	default:
		return old, Invalid
	}
	b, e := yaml.Marshal(p)
	if e != nil {
		return old, Invalid
	}
	if _, e = Parse(string(b)); e != nil {
		return old, errors.New("检查节点参数、重复规则和分组引用，不能删除仍在使用的节点")
	}
	old.YAML = string(b)
	old.Kind = "proxy"
	old.Enabled = true
	if old.Mode == "" {
		old.Mode = "rule"
	}
	if old.Port == 0 {
		old.Port = 7890
	}
	return old, nil
}
