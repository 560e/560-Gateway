package core

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestSourceAuthorization(t *testing.T) {
	g := Grant{Scope: "192.168.98.0/24"}
	if !g.Allows(netip.MustParseAddr("::ffff:192.168.98.5")) || !g.Valid("https://192.168.98.5/sub") || g.Valid("http://192.168.98.5/sub") || g.Valid("https://10.1.0.1") || g.Valid("https://192.168.98.5:8443") {
		t.Fatal("scope")
	}
	g.PlainHTTP = true
	if !g.Valid("http://192.168.98.5") || g.Allows(netip.MustParseAddr("127.0.0.1")) || g.Allows(netip.MustParseAddr("169.254.169.254")) || g.Allows(netip.MustParseAddr("8.8.8.8")) {
		t.Fatal("origin")
	}
	if (Grant{Scope: "10.0.0.0/8"}).Valid("https://10.0.0.1/") || ValidURL("https://127.0.0.1/") {
		t.Fatal("overbroad")
	}
}
func TestCustomPortsAndTransport(t *testing.T) {
	s := Settings{Enabled: true, Mode: "rule", Port: 18908, ControllerPort: 19876, TProxyPort: 19875, DNSPort: 19874, ProxyDNS: "1.1.1.1", Transparent: true, YAML: "mixed-port: 7890\nallow-lan: true\nproxies: []\nrules: ['DST-PORT,80,DIRECT','MATCH,REJECT']"}
	b, e := Generate(s, Token())
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{"127.0.0.1:19876", "port: 19875", "127.0.0.1:19874", "allow-lan: false", "mixed-port: 18908"} {
		if !strings.Contains(string(b), v) {
			t.Fatal(v)
		}
	}
	s.Port = s.ControllerPort
	if _, e := Generate(s, Token()); e == nil {
		t.Fatal("duplicate")
	}
	s.Port = 18908
	s, e = editProfile(s, Settings{Edit: "node", Item: Node{Name: "alpha", Type: "trojan", Password: "dummy-pass", Port: 443, Server: "node.example", TLS: true, Network: "ws"}})
	if e != nil {
		t.Fatal(e)
	}
	s, e = editProfile(s, Settings{Edit: "node", Original: "alpha", TransportEdit: true, Item: Node{Name: "alpha", Type: "trojan", Port: 443, Network: "grpc", TLS: true}})
	if e != nil || !strings.Contains(s.YAML, "network: grpc") || !strings.Contains(s.YAML, "dummy-pass") {
		t.Fatal(e)
	}
	s, e = editProfile(s, Settings{Edit: "subscription", YAML: "proxies: []"})
	if e != nil || s.Port != 18908 || s.DNSPort != 19874 {
		t.Fatal("subscription reset ports")
	}
}
func TestPolicyChecks(t *testing.T) {
	s := Settings{Cache: 512, ViaProxy: true, Domain: "corp.test", Resolver: "192.168.18.1", TailDomain: "test.ts.net", TailResolver: "100.100.100.100", ReverseCIDR: "192.168.18.0/24", InternalTest: "app.corp.test", DNSFallback: "8.8.8.8"}
	if err := validateDNS(&s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dnsConfig(s), "strict-order") {
		t.Fatal("missing fallback")
	}
	s.InternalTest = "outside.example"
	if validateDNS(&s) == nil {
		t.Fatal("unapproved internal test")
	}
	for _, rule := range []string{
		`{"nftables":[{"chain":{"table":"foreign","name":"x","hook":"forward","policy":"drop"}}]}`,
		`{"nftables":[{"chain":{"table":"other","name":"y","hook":"prerouting","prio":-150}}]}`,
		`{"nftables":[{"rule":{"table":"vpn","chain":"other","expr":[{"tproxy":{}}]}}]}`,
	} {
		if _, e := inspectHooks([]byte(rule)); e == nil {
			t.Fatal("hook conflict")
		}
	}
	if _, e := inspectHooks([]byte(`{"nftables":[{"chain":{"table":"gateway560","hook":"forward","policy":"drop"}}]}`)); e != nil {
		t.Fatal(e)
	}
	j := Journal{Change: Change{Status: "awaiting_confirm", AppliedAt: 50, Deadline: time.Now().Unix() + 120, ID: "x", Digest: "y"}}
	if _, e := j.change(Request{Op: "confirm", ConnectedAt: 49, ID: "x", Digest: "y"}); e == nil || j.Change.Status != "awaiting_confirm" {
		t.Fatal("stale connection")
	}
}
