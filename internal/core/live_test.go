package core

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestLive(t *testing.T) {
	if os.Getenv("GW_LIVE") != "yes" {
		t.Skip("isolated lab only")
	}
	s, e := networkSettings(Settings{Kind: "network", Enabled: true, IPv4: true, NAT: true, LAN: "192.168.18.2", CIDR: "192.168.18.0/24", Router: "192.168.18.1", Interface: "gwtest", Clients: []Device{{IP: "192.168.18.7", Policy: "proxy", Failure: "block", DNS: true}}})
	if e != nil {
		t.Fatal(e)
	}
	var l Lease
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	client := func(want string) {
		t.Helper()
		c := exec.Command("ip", "netns", "exec", "client", "./traffic", "client", want)
		b, e := c.CombinedOutput()
		t.Log(string(b))
		must(e)
	}
	apply := func(healthy bool) {
		t.Helper()
		rules, e := l.prepare(s, healthy)
		if e != nil {
			t.Log(rules)
			t.Fatal(e)
		}
		must(l.install(s, rules, healthy))
	}
	const base = "http://192.168.18.1"
	grant := Grant{Scope: "192.168.18.1/32", PlainHTTP: true}
	grants := map[string]Grant{base + "/config": grant}
	if _, e = FetchGranted(base+"/config", grants); e == nil {
		t.Fatal("unapproved provider accepted")
	}
	grants[base+"/provider"] = grant
	candidate, e := FetchGranted(base+"/config", grants)
	must(e)
	profile, e := Parse(candidate)
	must(e)
	if len(profile.Groups) != 1 || len(profile.Proxies) != 1 || profile.Groups[0].Proxies[0] != "origin" {
		t.Fatal("provider not resolved")
	}
	grants[base+"/vless"] = grant
	links, err := FetchGranted(base+"/vless", grants)
	must(err)
	vless, err := Parse(links)
	must(err)
	if len(vless.Proxies) != 1 || vless.Proxies[0].Type != "vless" || !vless.Proxies[0].TLS {
		t.Fatal("encoded VLESS subscription")
	}
	t.Log("VLESS subscription retrieved from local fixture and decoded")
	for _, path := range []string{"/big", "/redirect", "/missing"} {
		if _, e = grant.download(base + path); e == nil {
			t.Fatal(path)
		}
	}
	t.Log("Scoped source and nested provider passed. Unauthorized source, redirect, oversize and bad HTTP status refused.")
	apply(true)
	client("success")
	t.Log(l.R)
	apply(false)
	client("denied")
	s.Clients[0].Failure = "direct"
	apply(false)
	client("success")
	s.Clients[0].Policy = "direct"
	s.Transparent = false
	apply(true)
	client("success")
	must(l.clear())
	if readTrim("/proc/sys/net/ipv4/conf/gwtest/forwarding") != "0" {
		t.Fatal("forwarding not restored")
	}
	saved := s
	s, e = networkSettings(Settings{Kind: "network", Enabled: true, Gateway: true, Failure: "direct", IPv4: true, NAT: true, LAN: s.LAN, CIDR: s.CIDR, Router: s.Router, Interface: s.Interface})
	must(e)
	bad := s
	bad.Router = s.LAN
	if _, err := networkSettings(bad); err == nil {
		t.Fatal("gateway loop")
	}
	apply(true)
	client("success")
	if rows := meterView(s, Settings{}); len(rows) != 1 || rows[0].Upload == 0 || rows[0].Download == 0 {
		t.Fatal("LAN meters", rows)
	}
	apply(false)
	client("success")
	s.Failure = "block"
	apply(false)
	client("denied")
	s.Failure = "direct"
	apply(false)
	must(l.clear())
	t.Log("single-arm gateway without client registration passed")
	s = saved
	_, e = Run(3, "ip", "link", "add", "tailscale0", "type", "dummy")
	must(e)
	mesh := Settings{Routes: []string{"192.168.18.0/24"}}
	must(meshForward(mesh, true))
	must(meshForward(mesh, false))
	must(meshForward(mesh, false))
	if readTrim(meshPath("gwtest")) != "1" || readTrim(meshPath("tailscale0")) != "1" {
		t.Fatal("mesh forwarding")
	}
	shared := Settings{Kind: "network", Enabled: true, Gateway: true, Failure: "direct", IPv4: true, NAT: true, LAN: s.LAN, CIDR: s.CIDR, Router: s.Router, Interface: s.Interface}
	shared, e = networkSettings(shared)
	must(e)
	must(meshForward(mesh, false, shared))
	client("success")
	must(meshForward(mesh, false))
	client("denied")
	t.Log("same-interface return coexists with Mesh guard, removed on rollback")
	// Exit can be added to or withdrawn from a subnet independently.
	must(os.WriteFile(v6Forward, []byte("0"), 0600))
	ra := v6Conf + "gwtest/accept_ra"
	must(os.WriteFile(ra, []byte("1"), 0600))
	exit := mesh
	exit.Exit = true
	must(meshForward(exit, true))
	if readTrim(v6Forward) != "0" || readTrim(ra) != "1" {
		t.Fatal("preview mutated forwarding")
	}
	must(meshForward(exit, false))
	must(meshForward(exit, false))
	if readTrim(v6Forward) != "1" || readTrim(ra) != "2" {
		t.Fatal("exit forwarding and RA")
	}
	guard, e := Run(3, "nft", "list", "table", "inet", "gw560_mesh")
	must(e)
	if !strings.Contains(string(guard), "ipv6 drop") {
		t.Fatal("missing IPv6 guard")
	}
	must(meshForward(mesh, false))
	if readTrim(v6Forward) != "0" || readTrim(ra) != "1" || readTrim(meshPath("gwtest")) != "1" {
		t.Fatal("subnet lost or IPv6 not restored")
	}
	must(os.WriteFile(v6Forward, []byte("1"), 0600))
	must(meshForward(exit, false))
	must(meshForward(mesh, false))
	if readTrim(v6Forward) != "1" {
		t.Fatal("external forwarding overwritten")
	}
	must(os.WriteFile(v6Forward, []byte("0"), 0600))
	t.Log("independent exit, guard, RA, rollback and ownership passed")
	must(meshForward(Settings{}, false))
	if readTrim(meshPath("gwtest")) != "0" {
		t.Fatal("mesh forwarding cleanup")
	}
	_, e = Run(3, "ip", "link", "del", "tailscale0")
	must(e)
	t.Log("mesh forwarding applied and restored")
	s.DNS = true
	s.Upstream = "1.1.1.1"
	s.TestDomain = "outside.example"
	s.ViaProxy = true
	s.DNSPort = 11053
	s.Domain = "test"
	s.TailDomain = "tail.test"
	s.TailResolver = "192.168.18.1"
	s.ReverseCIDR = "192.168.18.0/24"
	s.InternalTest = "origin.tail.test"
	s.DNSFallback = "9.9.9.9"
	s.Resolver = "192.168.18.1"
	s.Cache = 64
	rules, e := l.prepare(s, true)
	must(e)
	must(l.batch(rules, false))
	// Standalone process instead of systemd inside netns.
	dir := t.TempDir()
	file := dir + "/dns.conf"
	must(Atomic(file, []byte(dnsConfig(s))))
	c := exec.Command("dnsmasq", "--keep-in-foreground", "--pid-file=", "--conf-file="+file)
	c.Stderr = os.Stderr
	must(c.Start())
	defer func() { c.Process.Kill(); c.Wait() }()
	time.Sleep(time.Second)
	must(probeDNS(s))
	resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, s.LAN+":53")
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	names, e := resolver.LookupAddr(ctx, "192.168.18.1")
	must(e)
	if len(names) == 0 || names[0] != "origin.test." {
		t.Fatal("PTR failure", names)
	}
	t.Log("Mihomo DNS upstream, split DNS and reverse lookup passed")
	for _, proto := range []string{"tcp", "udp"} {
		cmd := exec.Command("ip", "netns", "exec", "client", os.Args[0], "-test.run=TestLookup")
		cmd.Env = append(os.Environ(), "LOOKUP="+proto)
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Log(string(b))
			t.Fatal(e)
		}
	}
	t.Log("authorized DNS passed")
	for _, proto := range []string{"tcp", "udp"} {
		cmd := exec.Command("ip", "netns", "exec", "origin", os.Args[0], "-test.run=TestLookup")
		cmd.Env = append(os.Environ(), "LOOKUP="+proto, "DENY_DNS=yes")
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatal(string(b), e)
		}
	}
	t.Log("unauthorized DNS denied")
	must(pipeline("nft", "add rule inet gateway560 guard counter\n", "-f", "-"))
	if l.clear() == nil {
		t.Fatal("foreign table edit not detected")
	}
	b, _ := Run(2, "nft", "list", "tables")
	if !strings.Contains(string(b), "gateway560") {
		t.Fatal("external rule removed")
	}
	t.Log("ownership conflict preserved")
}
func TestLookup(t *testing.T) {
	proto := os.Getenv("LOOKUP")
	if proto == "" {
		t.Skip()
	}
	c, e := net.DialTimeout(proto, "192.168.18.2:53", time.Second)
	deny := os.Getenv("DENY_DNS") == "yes"
	if deny && proto == "tcp" {
		if e == nil {
			c.Close()
			t.Fatal("unauthorized TCP connection")
		}
		return
	}
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	b := []byte("\x00\x05\x01\x00\x00\x01\x00\x00\x00\x00\x00\x00\x06origin\x04test\x00\x00\x01\x00\x01")
	if proto == "tcp" {
		b = append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...)
	}
	if _, e = c.Write(b); e != nil {
		t.Fatal(e)
	}
	if proto == "tcp" {
		if _, e = io.ReadFull(c, make([]byte, 2)); e != nil {
			t.Fatal(e)
		}
	}
	r := make([]byte, 1024)
	n, e := c.Read(r)
	if deny {
		if e == nil {
			t.Fatal("unauthorized UDP reply")
		}
		return
	}
	if e != nil || n < 12 || r[7] != 1 {
		t.Fatal(n, e)
	}
}

func TestWholeLANSave(t *testing.T) {
	if os.Getenv("GW_LIVE") != "yes" {
		t.Skip("isolated lab only")
	}
	s := Settings{Kind: "network", Gateway: true, Failure: "direct", IPv4: true, NAT: true, LAN: "192.168.18.2", CIDR: "192.168.18.0/24", Router: "192.168.18.1", Interface: "gwtest"}
	for _, enabled := range []bool{false, true, false} {
		s.Enabled = enabled
		next, err := networkSettings(s)
		if err != nil || next.Enabled != enabled || next.Transparent != enabled || !next.Gateway || next.CIDR != s.CIDR || next.Interface != s.Interface {
			t.Fatalf("whole LAN settings lost: %+v %v", next, err)
		}
		s = next
	}
}
