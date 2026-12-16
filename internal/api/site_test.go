package api

import (
	"gateway560/internal/core"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSite(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.db.Close() }()
	if current, e := s.site(); e != nil || current != defaultSite {
		t.Fatal("defaults")
	}
	val := defaultSite
	val.Name = "本地站点"
	val.Color = "#2060B0"
	val.Filing = "公开"
	key := core.Token()
	submit := func(role string, csrf bool, expected int) {
		t.Helper()
		req := httptest.NewRequest("PUT", "http://"+s.host+"/api/v1/system/site", strings.NewReader(string(core.JSON(M{"Site": val}))))
		req.Header.Set("Origin", "http://"+s.host)
		req.Header.Set("Content-Type", "application/json")
		if role != "" {
			req.AddCookie(&http.Cookie{Name: "gw560", Value: key})
			s.sessions[core.Hash([]byte(key))] = Session{Role: role, CSRF: "token", Until: time.Now().Add(time.Hour).Unix()}
			if csrf {
				req.Header.Set("X-CSRF-Token", "token")
			}
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("role %s got %d want %d", role, w.Code, expected)
		}
	}
	submit("", false, 401)
	submit("viewer", true, 403)
	submit("admin", false, 403)
	submit("admin", true, 200)
	submit("admin", true, 422)
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	next, e := New(dir, s.host)
	if e != nil {
		t.Fatal(e)
	}
	s = next
	val.Color = "#2060b0"
	val.Revision = 1
	if got, e := s.site(); e != nil || got != val {
		t.Fatal("stored branding")
	}
	for _, name := range []string{"  ", "<b>", "first\nsecond", strings.Repeat("界", 33)} {
		val.Name = name
		submit("admin", true, 422)
	}
	val.Name = "站点"
	val.Color = "url(https://example.org)"
	submit("admin", true, 422)
}
