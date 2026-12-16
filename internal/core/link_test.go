package core

import (
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestLinkPolicy(t *testing.T) {
	p := Peer{ID: "a", TailscaleIPs: []string{"100.90.42.6", "fd7a:115c:a1e0::5"}}
	for _, d := range [][]string{nil, {"100.90.42.8"}, {"100.90.42.6", "100.90.42.6"}, {"10.0.0.1"}} {
		if _, e := linkPeers(d, []Peer{p}); e == nil {
			t.Fatal("unexpected authorization")
		}
	}
	b, e := linkPeers([]string{"100.90.42.6"}, []Peer{p})
	if e != nil || b[0].V6 == "" {
		t.Fatal("dual stack")
	}
	p.Expired = true
	if _, e = linkPeers([]string{"100.90.42.6"}, []Peer{p}); e == nil {
		t.Fatal("expired")
	}
	s := Settings{ViaNode: "lab", Enabled: true}
	if linkNode(s, Settings{Enabled: true, YAML: testWS, Mode: "rule"}) == nil {
		t.Fatal("node removed")
	}
}

func TestLinkOrigin(t *testing.T) {
	if os.Getenv("GW_LINK_LAB") != "yes" {
		t.Skip()
	}
	go func() {
		c, e := net.ListenPacket("udp4", "223.5.5.5:53")
		if e != nil {
			panic(e)
		}
		defer c.Close()
		for {
			var b [32]byte
			_, a, e := c.ReadFrom(b[:])
			if e != nil {
				return
			}
			c.WriteTo([]byte("dns-ok"), a)
		}
	}()
	go func() {
		http.ListenAndServe("203.0.113.17:8080", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host == "fixture.example.test" {
				w.Write([]byte("hostname-ok"))
			}
		}))
	}()
	t.Fatal(http.ListenAndServe(":8181", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "HEAD" {
			time.Sleep(20 * time.Millisecond)
			w.WriteHeader(204)
			return
		}
		addr, _, _ := net.SplitHostPort(r.RemoteAddr)
		w.Write([]byte(addr))
	})))
}
func TestLinkHTTP(t *testing.T) {
	if os.Getenv("GW_LINK_LAB") != "yes" {
		t.Skip()
	}
	d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(os.Getenv("SRC"))}}
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DialContext: d.DialContext}}
	request, e := http.NewRequest("GET", "http://"+os.Getenv("DST")+":8181/", nil)
	if e != nil {
		t.Fatal(e)
	}
	if os.Getenv("WANT") == "hostname-ok" {
		request.URL.Host = os.Getenv("DST") + ":8080"
		request.Host = "fixture.example.test"
	}
	r, e := client.Do(request)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if string(b) != os.Getenv("WANT") {
		t.Fatalf("got %s", b)
	}
}
func TestLinkDNS(t *testing.T) {
	if os.Getenv("GW_LINK_LAB") != "yes" {
		t.Skip()
	}
	c, e := net.Dial("udp4", "8.8.8.8:53")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	c.Write([]byte("query"))
	var b [32]byte
	n, e := c.Read(b[:])
	if e != nil || string(b[:n]) != "dns-ok" {
		t.Fatal("DNS", e)
	}
}
func TestLinkLab(t *testing.T) {
	if os.Getenv("GW_LINK_LAB") != "yes" {
		t.Skip()
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	start := func(cfg []byte) *exec.Cmd {
		dir := t.TempDir()
		must(os.WriteFile(dir+"/config.yaml", cfg, 0600))
		c := exec.Command("mihomo", "-d", dir)
		c.Stderr = os.Stderr
		c.Stdout = os.Stdout
		must(c.Start())
		t.Cleanup(func() {
			if c.ProcessState == nil {
				c.Process.Kill()
				c.Wait()
			}
		})
		return c
	}
	const id = "11111111-2222-4333-8444-555555555555"
	serverConfig := []byte("log-level: silent\nhosts:\n  fixture.example.test: 203.0.113.17\nlisteners:\n  - name: test\n    type: vless\n    listen: 127.0.0.1\n    port: 18343\n    allow-insecure: true\n    users:\n      - username: test\n        uuid: " + id + "\nrules: ['MATCH,DIRECT']\n")
	remote := start(serverConfig)
	p := Settings{Enabled: true, Mode: "rule", Port: 17890, ViaNode: "lab", YAML: "vless://" + id + "@127.0.0.1:18343?type=tcp#lab"}
	raw, e := vlessYAML(p.YAML)
	must(e)
	p.YAML = strings.Replace(raw, "rules: []", "rules: ['MATCH,DIRECT']", 1)
	p.meshMode = "smart"
	p.Gateway = true
	p.Transparent = true
	p.Routing = &RoutePolicy{Strategy: "fixed", ProxySites: []string{"fixture.example.test"}, DirectSites: []string{"direct.example.test"}, Assignments: []SourceRoute{{IP: "100.90.42.6", Mode: "smart", Node: "lab"}}}
	b, e := Generate(p, "test")
	must(e)
	client := start(b)
	time.Sleep(time.Second)
	if !linkListening() {
		out, _ := Run(2, "ss", "-lnut")
		t.Fatal("listener", string(out))
	}
	s := Settings{Enabled: true, Kind: linkKind, Mode: "smart", Failure: "direct", DNS: true, ViaNode: "lab", Bindings: []LinkPeer{{ID: "1", V4: "100.90.42.6", V6: "fd7a:115c:a1e0::5"}}}
	check := func(dst, src, want string) {
		t.Helper()
		out, err := exec.Command("ip", "netns", "exec", "client", "env", "SRC="+src, "DST="+dst, "WANT="+want, "./check", "-test.run", "^TestLinkHTTP$").CombinedOutput()
		if (err != nil) != (want == "") || want == "" && !strings.Contains(strings.ToLower(string(out)), "timeout") {
			t.Fatal(dst, src, string(out), err, "expected", want)
		}
	}
	s.inspect = true
	testRules, e := linkRules(s, "test", false)
	must(e)
	cmd := exec.Command("nft", "-c", "-f", "-")
	cmd.Stdin = strings.NewReader(testRules)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(string(out[:min(200, len(out))]))
	}
	must(linkInstall(s, false, true))
	must(linkInstall(s, false, false))
	const selected = "100.90.42.6"
	const external = "203.0.113.17"
	const domestic = "183.240.99.224"
	const proxy = "192.168.50.1"
	check(domestic, selected, proxy)
	check(external, "100.90.42.7", "100.90.42.7")
	check(external, selected, proxy)
	check("198.51.100.200", selected, "hostname-ok")
	check(domestic, selected, "hostname-ok")
	t.Log("forced site overrides domestic route")
	lan, e := networkSettings(Settings{Kind: "network", Enabled: true, Gateway: true, IPv4: true, NAT: true, Failure: "block", LAN: proxy, CIDR: "192.168.50.0/24", Router: "192.168.50.2", Interface: "labwan"})
	must(e)
	// This namespace has a simulated tailscale0 without tailscaled. Use
	// fixed, isolated lab resources here. TestLive covers real allocation.
	lease := Lease{Owner: "lab", Boot: boot(), Interface: lan.Interface, Prior: "1", R: Resources{Mark: 1, Table: 10560, Priority: 1560}}
	rules, e := lease.render(lan, nil, true)
	must(e)
	must(lease.install(lan, rules, true))
	res, err := exec.Command("ip", "netns", "exec", "desktop", "env", "SRC=192.168.50.7", "DST="+domestic, "WANT=hostname-ok", "./check", "-test.run", "^TestLinkHTTP$").CombinedOutput()
	if err != nil {
		out, _ := Run(2, "nft", "list", "counters", "table", "inet", "gateway560")
		t.Log(string(out))
		t.Fatal("LAN proxy", string(res), err)
	}
	if rows := meterView(lan, s); len(rows) != 2 {
		t.Fatal("combined meters", rows)
	}
	check(domestic, selected, "hostname-ok")
	must(lease.clear())
	t.Log("LAN and Mesh share the VLESS listener policy, independent meters")
	check("[2001:db8:2::9]", "fd7a:115c:a1e0::5", "2001:db8:1::1")
	check("192.168.50.2", selected, selected)
	_, e = Run(4, "ip", "netns", "exec", "client", "./check", "-test.run", "^TestLinkDNS$")
	must(e)
	j := Journal{Link: s}
	view := j.linkView()
	t.Log(view["direct"], view["proxy"], view["dns"])
	for _, k := range []string{"proxy", "dns"} {
		if n, _ := view[k].(uint64); n == 0 {
			t.Fatal("counter", k)
		}
	}
	must(conflictCheck())
	if rows := meterView(Settings{}, s); len(rows) != 1 || rows[0].IP != selected || rows[0].Upload == 0 || rows[0].Download == 0 {
		t.Fatal("Mesh meters", rows)
	}
	s.Mode = "global"
	must(linkInstall(s, false, false))
	check(domestic, selected, proxy)
	remote.Process.Kill()
	remote.Wait()
	check(domestic, selected, proxy)
	out, err := exec.Command("ip", "netns", "exec", "client", "env", "SRC="+selected, "DST="+external, "WANT="+proxy, "./check", "-test.run", "^TestLinkHTTP$").CombinedOutput()
	if err == nil || strings.Contains(string(out), "got 100.90.42.6") {
		t.Fatal("failed node bypassed the configured VLESS route", string(out))
	}
	client.Process.Kill()
	client.Wait()
	check(external, selected, selected)
	must(linkInstall(s, true, false))
	check(external, selected, selected)
	s.Failure = "block"
	must(linkInstall(s, true, false))
	check(external, selected, "")
	must(linkInstall(Settings{}, false, false))
	check(external, selected, selected)
	must((linkLease{}).routing(true, true))
	start(serverConfig)
	time.Sleep(600 * time.Millisecond)
	p.YAML, e = vlessYAML("vless://" + id + "@127.0.0.1:18342?type=tcp#offline\nvless://" + id + "@127.0.0.1:18343?type=tcp#lab")
	must(e)
	for _, strategy := range []string{"fallback", "url-test"} {
		p.Routing = &RoutePolicy{Strategy: strategy, Primary: "offline"}
		cfg, err := Generate(p, "test")
		must(err)
		proc := start([]byte(strings.ReplaceAll(string(cfg), "https://www.gstatic.com/generate_204", "http://203.0.113.17:8181")))
		var current struct{ Now string }
		for i := 0; i < 25; i++ {
			time.Sleep(200 * time.Millisecond)
			if controller(p, "test", "GET", "proxies/"+poolName, nil, &current) == nil && current.Now == "lab" {
				break
			}
		}
		if current.Now != "lab" {
			for _, name := range []string{"offline", "lab"} {
				var summary struct {
					Alive   bool
					History []struct{ Delay int }
					Extra   map[string]struct {
						Alive   bool
						History []struct{ Delay int }
					}
				}
				must(controller(p, "test", "GET", "proxies/"+name, nil, &summary))
				t.Log(name, summary)
			}
			t.Fatal("selection", strategy, current.Now)
		}
		proc.Process.Kill()
		proc.Wait()
		t.Log(strategy, "selected reachable VLESS backup")
	}
	t.Log("dual stack, smart/global, per-peer, DNS, counters, failover, block and removal passed")
}
