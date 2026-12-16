package api

import (
	"os"
	"strings"
	"testing"

	"gateway560/internal/core"
)

func TestVLESSSubscription(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	q := Input{Name: "local", URL: "vless://0123456789abcdef0123456789abcdef@example.org:443?security=tls#example", Daily: true}
	if _, e := s.route("POST", "subscriptions", q); e == nil {
		t.Fatal("scheduled direct links")
	}
	q.Daily = false
	result, e := s.route("POST", "subscriptions", q)
	if e != nil {
		t.Fatal(e)
	}
	id := result.(string)
	path := "subscriptions/" + id
	file := dir + "/sub-" + id
	if st, e := os.Stat(file); e != nil || st.Mode().Perm() != 0600 || len(s.grants()) != 0 {
		t.Fatal("secret storage", e)
	}
	if _, e = s.route("PUT", path, Input{Name: "edit"}); e != nil || read(file) != q.URL {
		t.Fatal("edit", e)
	}
	r, e := s.route("POST", path+"/test", Input{})
	if e != nil || r.(M)["nodes"] != 1 || read(file+".cache") != "" {
		t.Fatal("test", e)
	}
	if _, e = s.pull(id); e != nil || !strings.Contains(read(file+".cache"), "type: vless") {
		t.Fatal("cache", e)
	}
	if _, e = s.route("PUT", path, Input{Name: "edit", URL: q.URL + "\nvless://invalid"}); e == nil || read(file) != q.URL || read(file+".cache") == "" {
		t.Fatal("bad link overwrote cache")
	}
	rows, e := s.route("GET", "subscriptions", Input{})
	if e != nil || strings.Contains(string(core.JSON(rows)), "01234567") || !strings.Contains(string(core.JSON(rows)), "\"links\":true") {
		t.Fatal("index", e)
	}
}
