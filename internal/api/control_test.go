package api

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/netip"
	"os"

	"gateway560/internal/core"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestControls(t *testing.T) {
	dir := t.TempDir()
	s, e := New(dir, "127.0.0.1:56080")
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	q := Input{Name: "monthly", URL: "https://example.com/private", Interval: 72, Daily: true}
	raw, e := s.route("POST", "subscriptions", q)
	if e != nil {
		t.Fatal(e)
	}
	path := "subscriptions/" + raw.(string)
	rows, e := s.route("GET", "subscriptions", Input{})
	if e != nil || strings.Contains(string(core.JSON(rows)), "private") || !s.providers()[q.URL] {
		t.Fatal("subscription index", e)
	}
	if _, e = s.route("PUT", path, Input{Name: "paused", Disabled: true}); e != nil {
		t.Fatal(e)
	}
	if len(s.providers()) != 0 {
		t.Fatal("paused provider")
	}
	if _, e = s.route("POST", path+"/refresh", Input{}); e != core.Conflict {
		t.Fatal("paused refresh", e)
	}
	if _, e = s.route("DELETE", path, Input{}); e != nil {
		t.Fatal(e)
	}
	var n int
	if s.db.QueryRow("select (select count(*) from subs)+(select count(*) from schedule)+(select count(*) from suboptions)").Scan(&n) != nil || n != 0 {
		t.Fatal("subscription cleanup")
	}
	v, e := s.job(func() (any, error) { return "ok", nil })
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		result, e := s.jobInfo(v.(M)["job"].(string))
		if e != nil {
			t.Fatal(e)
		}
		if result.(M)["state"] == "done" && result.(M)["result"] == "ok" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job timeout")
}
func TestPasswordAndSessions(t *testing.T) {
	s, e := New(t.TempDir(), "127.0.0.1:56080")
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	old := core.Token()
	salt := core.Token()
	if _, e = s.db.Exec("insert into users values(?,?,?,'admin')", "admin", salt, key(old, salt)); e != nil {
		t.Fatal(e)
	}
	u := Session{User: "admin", Role: "admin", CSRF: core.Token(), Until: time.Now().Unix() + 10}
	k := core.Token()
	s.sessions[k] = u
	other := core.Token()
	s.sessions[other] = u
	if _, e = s.accounts("DELETE", "auth/sessions", k, u, Input{Request: core.Request{ID: other[:24]}}); e != nil || len(s.sessions) != 1 {
		t.Fatal("revoke")
	}
	r := httptest.NewRequest("PUT", "http://"+s.host+"/api/v1/auth/password", strings.NewReader("{}"))
	r.Header.Set("Origin", "https://example.com")
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "gw560", Value: k})
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("origin")
	}
	if _, e = s.accounts("PUT", "auth/password", k, u, Input{Current: old, Password: "示例12345"}); e != core.Invalid {
		t.Fatal("accepted seven characters", e)
	}
	if _, e = s.accounts("PUT", "auth/password", k, u, Input{Current: old, Password: "示例123456"}); e != nil || len(s.sessions) != 0 {
		t.Fatal("credentials must revoke active sessions", e)
	}
	if _, e = s.access("PUT", Access{Address: "0.0.0.0:8443", CIDR: "0.0.0.0/0"}); e == nil {
		t.Fatal("public address")
	}
}

func TestManagementSources(t *testing.T) {
	ip := netip.MustParseAddr
	listener := ip("192.168.5.1")
	sources, err := accessPrefixes("192.168.5.20/32, 100.64.0.9/32", listener)
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"192.168.5.20", "100.64.0.9"} {
		if !sourceAllowed(ip(host), sources) {
			t.Fatal("rejected management host")
		}
	}
	for _, host := range []string{"192.168.5.21", "100.99.42.17", "8.8.8.8"} {
		if sourceAllowed(ip(host), sources) {
			t.Fatal("unexpected access")
		}
	}
	for _, bad := range []string{"192.168.5.20/32,", "192.168.5.0/24,0.0.0.0/0", "100.64.0.1/32,8.8.8.8/32", "100.64.0.1/32,::1/128", "192.168.5.20/24"} {
		if _, err := accessPrefixes(bad, listener); err == nil {
			t.Fatal("invalid source accepted")
		}
	}
}
func TestLocalAccess(t *testing.T) {
	s, err := New(t.TempDir(), "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	pair := fixture.TLS.Certificates[0]
	pk, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := Access{Address: ln.Addr().String(), CIDR: "100.64.0.9/32,127.0.0.1/32", Cert: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})), PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}))}
	defer ln.Close()
	if err := core.Atomic(s.dir+"/access.json", core.JSON(a)); err != nil {
		t.Fatal(err)
	}
	if s.restoreAccess() == nil || s.https != nil {
		t.Fatal("occupied port should trigger retry")
	}
	ln.Close()
	if err := s.restoreAccess(); err != nil || s.https == nil {
		t.Fatal("listener did not recover", err)
	}
	active := s.https
	if s.restoreAccess() != nil || s.https != active {
		t.Fatal("retry replaced active listener")
	}
	if _, err := s.access("DELETE", Access{}); err != nil || s.restoreAccess() != nil || s.https != nil {
		t.Fatal("retry must respect deletion", err)
	}
	next, err := newAccess(a, "10.7.1.77")
	if err != nil || next.CIDR != a.CIDR || next.PrivateKey == a.PrivateKey {
		t.Fatal("HTTPS migration", err)
	}
	if err = s.startTrial(Access{Address: "127.0.0.1:56080", Cert: next.Cert, PrivateKey: next.PrivateKey, CIDR: a.CIDR}); err == nil {
		t.Fatal("wrong SAN")
	}
	if _, err = s.access("PUT", a); err != nil {
		t.Fatal(err)
	}
	defer s.access("DELETE", Access{})
	for _, bad := range []string{"100.64.0.0/10", "192.168.0.0/16", "8.8.8.8", "10.1.0.2/32,10.1.0.3/32"} {
		if _, err = s.addManagementHost(Access{Address: a.Address, CIDR: bad}); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, host := range []string{"100.99.42.17", "100.99.42.17/32"} {
		if _, err = s.addManagementHost(Access{Address: a.Address, CIDR: host}); err != nil {
			t.Fatal(err)
		}
	}
	if s.extra.CIDR != a.CIDR+",100.99.42.17/32" || !strings.Contains(read(s.dir+"/access.json"), s.extra.CIDR) {
		t.Fatal("management host not persisted")
	}
	file, err := os.Stat(s.dir + "/access.json")
	if err != nil || file.Mode().Perm() != 0600 {
		t.Fatal("TLS file permissions")
	}
	info, err := s.access("GET", Access{})
	if err != nil || strings.Contains(string(core.JSON(info)), "PRIVATE KEY") {
		t.Fatal("sensitive metadata")
	}
	r, err := fixture.Client().Get("https://" + a.Address + "/api/v1/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatal(r.StatusCode)
	}
	if _, err = s.access("DELETE", Access{}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(s.dir + "/access.json"); !os.IsNotExist(err) {
		t.Fatal("TLS key retained")
	}
}

func TestLegacyValidation(t *testing.T) {
	h, _ := os.Hostname()
	b := Backup{1, h, core.Settings{Kind: "proxy", Port: 7890}}
	checksum := core.Hash(core.JSON(b))
	if !ValidLegacyBackup(b, checksum) {
		t.Fatal("valid backup rejected")
	}
	b.Settings.ControllerPort, b.Settings.TProxyPort, b.Settings.DNSPort, b.Settings.ProxyDNS = 19090, 17893, 11053, "1.1.1.1"
	if ValidLegacyBackup(b, checksum) || !ValidLegacyBackup(b, core.Hash(core.JSON(b))) {
		t.Fatal("custom port backup must match its own checksum")
	}
	b.Settings.Edit = "node"
	if ValidLegacyBackup(b, checksum) || ValidLegacyBackup(b, core.Hash(core.JSON(b))) {
		t.Fatal("unexpected settings in legacy backup")
	}
}
