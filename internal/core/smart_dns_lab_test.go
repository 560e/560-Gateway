package core

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// Run in a disposable network namespace with only loopback. Replace the two
// upstream transports with distinct local resolvers, keeping the real policy.
func TestSmartDNSLab(t *testing.T) {
	if os.Getenv("GW_DNS_LAB") != "1" {
		t.Skip("requires isolated DNS lab")
	}
	ifaces, err := net.Interfaces()
	if err != nil || len(ifaces) != 1 || ifaces[0].Name != "lo" {
		t.Fatal("need loopback only")
	}
	dir := t.TempDir()
	start := func(bin string, args ...string) *exec.Cmd {
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
		})
		return cmd
	}
	resolver := func(port string, answers ...string) *exec.Cmd {
		return start("dnsmasq", append([]string{"-k", "--no-resolv", "--no-hosts", "--pid-file=", "--port=" + port}, answers...)...)
	}
	resolver("11001", "--address=/cn.example/223.5.5.5", "--address=/cn.example/2400:3200::1", "--address=/bad.example/0.0.0.0", "--address=/bad.example/::", "--address=/#/8.8.8.8", "--address=/#/2001:4860:4860::8888")
	backup := func() *exec.Cmd {
		return resolver("11002", "--address=/#/1.1.1.1", "--address=/#/2606:4700:4700::1111")
	}
	upstream := backup()
	m := map[string]any{"external-controller": "127.0.0.1:9090"}
	settings := Settings{IPv6: true, Gateway: true, Routing: &RoutePolicy{ProxySites: []string{"force.example"}, DirectSites: []string{"direct.example"}}}
	if err := smartResolver(m, Profile{Proxies: []Node{{Name: "lab", Type: "vless", UDP: true}}}, settings); err != nil {
		t.Fatal(err)
	}
	d := m["dns"].(Map)
	d["nameserver"] = []string{"127.0.0.1:11001"}
	d["fallback"] = []string{"127.0.0.1:11002"}
	for k, v := range d["nameserver-policy"].(Map) {
		port := "11001"
		if len(v.([]string)) == 2 {
			port = "11002"
		}
		d["nameserver-policy"].(Map)[k] = []string{"127.0.0.1:" + port}
	}
	b, err := yaml.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "config.yaml"), b, 0600); err != nil {
		t.Fatal(err)
	}
	start(os.Getenv("GW_TEST_MIHOMO"), "-d", dir)
	flush := func() bool {
		return controller(Settings{ControllerPort: 9090}, "", "POST", "cache/dns/flush", nil, nil) == nil
	}
	deadline := time.Now().Add(12 * time.Second)
	for !flush() || !trustedProbe(1053, dnsChecks, true) {
		if time.Now().After(deadline) {
			t.Fatal("controller unavailable")
		}
		time.Sleep(100 * time.Millisecond)
	}
	r := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return net.Dial(network, "127.0.0.1:1053")
	}}
	lookup := func(name string, want [2]string) {
		t.Helper()
		for i, kind := range []string{"ip4", "ip6"} {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			a, e := r.LookupIP(ctx, kind, name+".example.")
			cancel()
			if e != nil || len(a) != 1 || a[0].String() != want[i] {
				t.Fatalf("%s %s: %v %v", name, kind, a, e)
			}
		}
	}
	domestic := [2]string{"223.5.5.5", "2400:3200::1"}
	lookup("cn", domestic)
	lookup("direct", [2]string{"8.8.8.8", "2001:4860:4860::8888"})
	for _, name := range []string{"other", "force", "bad"} {
		lookup(name, [2]string{"1.1.1.1", "2606:4700:4700::1111"})
	}
	probe := func() bool { return trustedProbe(1053, dnsChecks, true) }
	if !probe() {
		t.Fatal("healthy probe failed")
	}
	upstream.Process.Kill()
	upstream.Wait()
	if !flush() {
		t.Fatal("flush failed")
	}
	var h DNSHealth
	h.observe(100, probe, flush)
	h.observe(160, probe, flush)
	if h.Failures != 2 {
		t.Fatal("missing outage", h)
	}
	lookup("cn", domestic)
	backup()
	time.Sleep(200 * time.Millisecond)
	if !flush() {
		t.Fatal("flush failed")
	}
	h.observe(220, probe, flush)
	if h.Failures != 0 || h.Recovered != 220 {
		t.Fatal("missing recovery", h)
	}
}
