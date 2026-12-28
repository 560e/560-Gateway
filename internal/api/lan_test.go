package api

import (
	"crypto/tls"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestHeadlessLAN(t *testing.T) {
	for _, bad := range []string{"127.0.0.1/8", "192.168.2.3/8", "203.0.113.1/24", "100.64.0.1/10", "172.16.0.1/11", "10.0.0.1/32", "fd00::1/64"} {
		if validLAN(netip.MustParsePrefix(bad)) {
			t.Fatal(bad)
		}
	}
	p := netip.MustParsePrefix("192.168.22.12/23")
	if !validLAN(p) {
		t.Fatal(p)
	}
	a, e := issueAccess(Access{Address: "192.168.22.12:56080", CIDR: p.Masked().String()}, p.Addr().String(), []string{"560getway.local"}, time.Now().Add(time.Hour))
	if e != nil || accessAlias(a) != "560getway.local:56080" {
		t.Fatal(e)
	}
	if _, e = moveLAN(a, "560getway.local", netip.MustParsePrefix("192.168.24.13/23")); e == nil {
		t.Fatal("unexpected network change")
	}
	b, e := moveLAN(a, "560getway.local", netip.MustParsePrefix("192.168.23.50/23"))
	if e != nil || accessAlias(b) != accessAlias(a) {
		t.Fatal(e)
	}
	pair, e := tls.X509KeyPair([]byte(b.Cert), []byte(b.PrivateKey))
	if e != nil || pair.Leaf.VerifyHostname("192.168.23.50") != nil {
		t.Fatal("IP SAN")
	}
}

func TestFactoryAndTerminal(t *testing.T) {
	s, e := New(t.TempDir(), "127.0.0.1:56080")
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/", nil)
	factory := Input{Username: "admin", Password: "admin"}
	v, code := s.authenticate(w, r, "auth/login", factory)
	if code != 200 || v.(M)["mustChange"] != true || len(s.sessions) != 0 || w.Header().Get("Set-Cookie") != "" {
		t.Fatal("unsafe factory access")
	}
	factory.Token = read(s.dir + "/setup.token")
	if _, code = s.authenticate(w, r, "setup/initialize", factory); code != 400 {
		t.Fatal(code)
	}
	factory.Password = "temporary-test"
	if _, code = s.authenticate(w, r, "setup/initialize", factory); code != 200 {
		t.Fatal(code)
	}
	if _, e = terminalAdmin(s.db, "password", "admin"); e == nil {
		t.Fatal("weak password")
	}
	if _, e = terminalAdmin(s.db, "password", "second-test"); e != nil {
		t.Fatal(e)
	}
	if _, e = terminalAdmin(s.db, "rename", "new-admin"); e != nil {
		t.Fatal(e)
	}
	if _, code = s.authenticate(w, r, "auth/login", Input{Username: "admin", Password: "admin"}); code != 401 {
		t.Fatal(code)
	}
	if _, code = s.authenticate(w, r, "auth/login", Input{Username: "new-admin", Password: "second-test"}); code != 200 {
		t.Fatal(code)
	}
}
