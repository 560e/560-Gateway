package core

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestBoundaries(t *testing.T) {
	for _, s := range []string{"external-controller: 0.0.0.0:8080", "proxies: &a [*a]", "rules: [MATCH,xx]", "proxies: [{name: x, server: localhost, type: file, port: 80}]", "proxies: []\ntun: {enable: true}"} {
		if _, e := Parse(s); e == nil {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"::1", "::ffff:127.0.0.1", "192.168.0.5", "100.64.0.1", "169.254.169.254", "fc00::1", "2002::1", "64:ff9b::1"} {
		if public(netip.MustParseAddr(s)) {
			t.Fatal(s)
		}
	}
	if _, e := Fetch("https://127.0.0.1/secret"); e == nil {
		t.Fatal("loopback")
	}
	if meshCheck(Settings{AcceptRoutes: true}, []Peer{{AllowedIPs: []string{"10.2.0.0/16"}}}, []netip.Prefix{netip.MustParsePrefix("10.2.1.0/24")}) == nil {
		t.Fatal("overlap")
	}
	if _, e := allocate(0xffff, nil, nil); e == nil {
		t.Fatal("mark")
	}
	r, _ := allocate(3, map[int]bool{10560: true}, nil)
	if r.Mark != 4 || r.Table != 10561 {
		t.Fatal(r)
	}
	j := Journal{Revision: 1}
	if _, e := j.plan(Request{}); e == nil {
		t.Fatal("revision")
	}
	if _, e := j.change(Request{Op: "apply", Expected: 1}); e == nil {
		t.Fatal("empty id")
	}
}
func TestLab(t *testing.T) {
	if os.Getenv("GW560_ISOLATED") != "1" {
		t.Skip("requires isolated netns")
	}
	s := Settings{Enabled: true, Mode: "rule", Port: 17890, ControllerPort: 19090, DNSPort: 11053, ProxyDNS: "1.1.1.1", YAML: "proxies: []\nrules: ['MATCH,DIRECT']"}
	key := Token()
	b, e := Generate(s, key)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	file := dir + "/config.yaml"
	if e = Atomic(file, []byte(strings.Replace(string(b), "silent", "debug", 1))); e != nil {
		t.Fatal(e)
	}
	if out, e := exec.Command("mihomo", "-t", "-d", dir, "-f", file).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	c := exec.Command("mihomo", "-d", dir, "-f", file)
	c.Stderr = os.Stderr
	c.Stdout = os.Stdout
	if e = c.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { c.Process.Kill(); c.Wait() }()
	for n := 0; n < 30; n++ {
		time.Sleep(100 * time.Millisecond)
		if _, e = proxyAPI(Request{Op: "proxy/status"}, s, key); e == nil {
			break
		}
	}
	if e != nil {
		t.Fatal(e)
	}
	if _, e = proxyAPI(Request{Op: "proxy/status"}, s, "wrong"); e == nil {
		t.Fatal("bad secret")
	}
	time.Sleep(time.Second) // listener can precede tunnel readiness
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "gw560-ok") }))
	defer srv.Close()
	proxy, _ := url.Parse("http://127.0.0.1:17890")
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: srv.Client().Transport.(*http.Transport).TLSClientConfig, Proxy: http.ProxyURL(proxy)}}
	res, e := client.Get(srv.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ = io.ReadAll(res.Body)
	if string(b) != "gw560-ok" {
		t.Fatal(res.Status, string(b))
	}
	plain := httptest.NewServer(srv.Config.Handler)
	defer plain.Close()
	res, e = client.Get(plain.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, _ = io.ReadAll(res.Body)
	if string(b) != "gw560-ok" {
		t.Fatal(res.Status)
	}
	t.Log("Mihomo -t, authenticated API, DIRECT via mixed-port passed")
}
func TestNft(t *testing.T) {
	if os.Getenv("GW560_ISOLATED") != "1" {
		t.Skip("requires netns")
	}
	s := Settings{LAN: "192.168.18.2", Interface: "gwtest", CIDR: "192.168.18.0/24", Devices: []string{"192.168.18.7"}, IPv4: true, NAT: true, Failure: "block"}
	r, _ := allocate(0xff0000, nil, nil)
	for _, health := range []bool{false, true} {
		rules, e := Render(s, r, nil, health)
		if e != nil {
			t.Fatal(e)
		}
		c := exec.Command("nft", "-c", "-f", "-")
		c.Stdin = strings.NewReader(rules)
		if out, e := c.CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
}
