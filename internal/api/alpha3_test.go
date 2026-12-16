package api

import (
	"gateway560/internal/core"
	"strings"
	"testing"
)

func TestReleaseComparison(t *testing.T) {
	if compareRelease("Mihomo Meta v1.19.9 linux amd64", "v1.19.34") != "上游有新版本" || compareRelease("1.106.5", "v1.106.5") != "已是当前稳定版" || compareRelease("1.106.5", "v1.106.6-alpha") != "版本信息不可用" {
		t.Fatal("version comparison")
	}
}
func TestExplicitGrant(t *testing.T) {
	s, err := New(t.TempDir(), "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	in := Input{Name: "lab", URL: "http://192.168.98.5/private-path", Scope: "192.168.98.5/32", PlainHTTP: true}
	if _, e := s.route("POST", "subscriptions", in); e == nil {
		t.Fatal("missing confirmation")
	}
	in.Confirm = "authorize-source"
	id, e := s.route("POST", "subscriptions", in)
	if e != nil || s.grants()[in.URL].Scope != in.Scope {
		t.Fatal("missing grant", e)
	}
	rows, e := s.route("GET", "subscriptions", Input{})
	if e != nil || strings.Contains(string(core.JSON(rows)), "private-path") {
		t.Fatal("privacy")
	}
	if _, e = s.route("DELETE", "subscriptions/"+id.(string), Input{}); e != nil || len(s.grants()) != 0 {
		t.Fatal("stale grant", e)
	}
}
