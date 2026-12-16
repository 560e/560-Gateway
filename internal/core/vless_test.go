package core

import (
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testVLESS = "vless://11111111-2222-4333-8444-555555555555@node.example.org:443?"
const testWS = testVLESS + "encryption=none&type=ws&security=tls&sni=edge.example.org&host=ws.example.org&path=%2Fa%3Fed%3D2048&alpn=h2%2Chttp%2F1.1#%F0%9F%87%A8%F0%9F%87%B3%20%E6%B5%8B%E8%AF%95"
const testGRPC = "vless://0123456789abcdef0123456789abcdef@[2001:db8::1]:8443?type=grpc&mode=gun&security=tls&serviceName=example#测试"
const testReality = testVLESS + "type=tcp&security=reality&flow=xtls-rprx-vision&fp=chrome&sni=example.org&pbk=AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8&sid=1a2b&spx=%2F#DIRECT"
const testLinks = testWS + "\r\n\n" + testGRPC + "\n" + testReality + "\n" + testVLESS + "security=none"

func TestVLESS(t *testing.T) {
	for _, enc := range []*base64.Encoding{nil, base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		body := testLinks
		if enc != nil {
			body = enc.EncodeToString([]byte(body))
			body = body[:70] + "\r\n" + body[70:]
		}
		raw, e := ResolveGranted(body, nil)
		if e != nil || strings.Contains(raw, "vless://") {
			t.Fatal("resolve", e)
		}
		p, e := Parse(raw)
		if e != nil || len(p.Proxies) != 4 || len(p.Groups) != 1 || p.Rules[0] != "MATCH,VLESS" {
			t.Fatal("profile", e)
		}
		a, b, c, d := p.Proxies[0], p.Proxies[1], p.Proxies[2], p.Proxies[3]
		if a.Name != "测试" || !a.TLS || a.WS.Path != "/a?ed=2048" || a.WS.Headers.Host != "ws.example.org" || a.Servername != "edge.example.org" || len(a.ALPN) != 2 {
			t.Fatal("ws")
		}
		if b.Name != "测试 (2)" || b.Server != "2001:db8::1" || b.Port != 8443 || b.GRPC.Service != "example" || len(b.UUID) != 36 {
			t.Fatal("grpc")
		}
		if c.Name == "DIRECT" || c.Reality.ShortID != "1a2b" || c.Fingerprint != "chrome" || c.Flow != "xtls-rprx-vision" || d.TLS || d.Name != "VLESS 4" {
			t.Fatal("tcp")
		}
		s := Settings{Kind: "proxy", YAML: raw, Mode: "rule", Port: 7890}
		if strings.Contains(string(JSON(publicSettings(s))), a.UUID) {
			t.Fatal("credential exposed")
		}
		updated, e := editProfile(s, Settings{Edit: "node", Original: c.Name, TransportEdit: true, Item: Node{Name: c.Name, Type: "vless", Port: 8443, TLS: true, Network: "tcp"}})
		if e != nil || !strings.Contains(updated.YAML, c.Reality.PublicKey) {
			t.Fatal("edit lost reality", e)
		}
	}
	p, e := Parse(testWS)
	if e != nil || p.Rules[0] != "MATCH,测试" {
		t.Fatal(e)
	}
}

func TestBadVLESS(t *testing.T) {
	for _, bad := range []string{"ss://secret", strings.Replace(testWS, "11111111", "secret", 1), strings.Replace(testWS, "443", "65536", 1), testVLESS + "type=xhttp", testVLESS + "type=ws&path=%2F%0A", testVLESS + "security=tls&allowInsecure=1", testVLESS + "flow=xtls-rprx-vision", testVLESS + "security=reality", testVLESS + "type=ws&type=tcp", testVLESS + "secret=x", testVLESS + "type=%ZZ"} {
		_, e := Resolve(testWS+"\n"+bad, nil)
		if e == nil || !strings.Contains(e.Error(), "第 2 行") || strings.Contains(e.Error(), "secret") || strings.Contains(e.Error(), "11111111") {
			t.Fatal("invalid link or leak", e)
		}
	}
	if _, err := Parse(strings.Repeat(testWS+"\n", 501)); err == nil {
		t.Fatal("node limit")
	}
	if ValidURL(testWS) || (Grant{PlainHTTP: true}).ValidateSource(testWS) == nil {
		t.Fatal("download grant allowed")
	}
}

func TestVLESSMihomo(t *testing.T) {
	if os.Getenv("GW_LIVE") != "yes" {
		t.Skip("isolated lab only")
	}
	b, err := Generate(Settings{YAML: testLinks, Port: 7890, Mode: "rule"}, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, "config.yaml"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("mihomo", "-t", "-d", dir).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
}

// Run both ends on loopback inside the lab's isolated network namespace.
func TestVLESSRoundTrip(t *testing.T) {
	if os.Getenv("GW560_ISOLATED") != "1" {
		t.Skip("requires isolated netns")
	}
	start := func(config []byte, addr string) *exec.Cmd {
		t.Helper()

		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), config, 0600); err != nil {
			t.Fatal(err)
		}
		c := exec.Command("mihomo", "-d", dir)
		c.Stderr = os.Stderr
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if c.ProcessState == nil {
				c.Process.Kill()
				c.Wait()
			}
		})
		for i := 0; i < 50; i++ {
			conn, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
			if e == nil {
				conn.Close()
				return c
			}
			time.Sleep(time.Millisecond * 50)
		}
		t.Fatal("listener unavailable", addr)
		return nil
	}
	const id = "11111111-2222-4333-8444-555555555555"
	// Plain TCP is limited to this isolated loopback fixture.
	peer := start([]byte("log-level: silent\nlisteners:\n  - name: lab\n    type: vless\n    listen: 127.0.0.1\n    port: 18343\n    allow-insecure: true\n    users:\n      - username: test\n        uuid: "+id+"\nrules: ['MATCH,DIRECT']\n"), "127.0.0.1:18343")
	raw, err := FetchGranted("vless://"+id+"@127.0.0.1:18343?type=tcp&security=none#lab", nil)
	if err != nil {
		t.Fatal(err)
	}
	config, err := Generate(Settings{YAML: raw, Port: 18344, ControllerPort: 18345, Mode: "rule"}, Token())
	if err != nil {
		t.Fatal(err)
	}
	start(config, "127.0.0.1:18344")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "ok-vless") }))
	defer srv.Close()
	proxy, _ := url.Parse("http://127.0.0.1:18344")
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true}}
	check := func() bool {
		res, e := client.Get(srv.URL)
		if e != nil {
			return false
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode == http.StatusOK && string(b) == "ok-vless"
	}
	for i := 0; !check(); i++ {
		if i == 5 {
			t.Fatal("no response through VLESS peer")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := peer.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	peer.Wait()
	if check() {
		t.Fatal("request bypassed VLESS peer")
	}
}
