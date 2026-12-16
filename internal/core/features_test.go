package core

import (
	"bytes"
	"os"
	"testing"
)

func TestSnapshots(t *testing.T) {
	h, _ := os.Hostname()
	x := Token()
	state := Snapshot{Version: 2, Host: h, Proxy: Settings{Kind: "proxy", Password: x, YAML: x}, Subscriptions: []Subscription{{URL: x}}}
	pass := Token()
	for _, p := range []string{"", pass} {
		a, e := pack(state, p)
		if e != nil || bytes.Contains(JSON(a), []byte(x)) {
			t.Fatal("sensitive export")
		}
		v, e := a.Open(p)
		if e != nil {
			t.Fatal(e)
		}
		if p == "" {
			if len(v.Subscriptions) != 0 || v.Proxy.YAML != "" || v.Proxy.Password != "" {
				t.Fatal("plain snapshot")
			}
		} else {
			if v.Proxy.Password != x || len(v.Subscriptions) != 1 {
				t.Fatal("encrypted snapshot")
			}
			if _, e := a.Open(Token()); e == nil {
				t.Fatal("wrong password accepted")
			}
		}
		a.Checksum = Token()
		if _, e = a.Open(p); e == nil {
			t.Fatal("digest")
		}
	}
	state.Host = "different-" + h
	a, _ := pack(state, "")
	if _, e := a.Open(""); e == nil {
		t.Fatal("cross host")
	}
}
func TestProfileChanges(t *testing.T) {
	secret := Token()
	node := Node{Type: "trojan", Name: "one", Server: "node.example.com", Port: 443, Password: secret, TLS: true}
	s, e := editProfile(Settings{}, Settings{Edit: "node", Item: node})
	if e != nil {
		t.Fatal(e)
	}
	node.Password = ""
	node.Server = ""
	node.Port = 444
	s, e = editProfile(s, Settings{Edit: "node", Item: node, Original: "one"})
	if e != nil || !bytes.Contains([]byte(s.YAML), []byte(secret)) || bytes.Contains(JSON(publicSettings(s)), []byte(secret)) {
		t.Fatal("secret handling", e)
	}
	if _, e = editProfile(s, Settings{Edit: "delete", Original: "one"}); e == nil {
		t.Fatal("dangling rule")
	}
	s, e = editProfile(s, Settings{Edit: "auto", Original: "test", Devices: []string{"one", "DIRECT"}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = editProfile(s, Settings{Edit: "rules", Rules: []string{"DOMAIN,a.example,test", "DOMAIN,a.example,one"}}); e == nil {
		t.Fatal("duplicate")
	}
	if _, e = Resolve("proxy-providers: {test: {type: http, url: https://example.com}}", nil); e == nil {
		t.Fatal("unapproved provider")
	}
	s.Transparent = true
	cfg, e := Generate(s, Token())
	if e != nil || !bytes.Contains(cfg, []byte("listen: 127.0.0.1")) {
		t.Fatal("transparent listener", e)
	}
}
func TestRouteEvidence(t *testing.T) {
	r := "192.168.0.0/24"
	s := Settings{Routes: []string{r}, Exit: true}
	if approval(s, nil)[r] != "已申请，审批未知" {
		t.Fatal("missing evidence")
	}
	p := Peer{PrimaryRoutes: []string{r}, ExitNodeOption: true}
	if approval(s, &p)[r] != "已成为主路由" || approval(s, &p)["出口节点"] != "已批准，可供选择" {
		t.Fatal("approval")
	}
	p = Peer{AllowedIPs: []string{"0.0.0.0/0"}}
	if approval(s, &p)["出口节点"] == "已批准，可供选择" {
		t.Fatal("partial exit evidence")
	}
	p.AllowedIPs = append(p.AllowedIPs, "::/0")
	if approval(s, &p)["出口节点"] != "已批准，可供选择" {
		t.Fatal("dual-stack exit evidence")
	}
}
