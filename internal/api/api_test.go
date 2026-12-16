package api

import (
	"encoding/json"
	"gateway560/internal/core"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuth(t *testing.T) {
	dir := t.TempDir()
	s, e := New(dir, "127.0.0.1:56080")
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	var cookie *http.Cookie
	csrf := ""
	call := func(op, body string, expected int) []byte {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		r := httptest.NewRequest(method, "http://"+s.host+"/api/v1/"+op, strings.NewReader(body))
		r.Header.Set("Origin", "http://"+s.host)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != expected {
			t.Fatal(op, w.Code, expected, w.Body.String())
		}
		if cs := w.Result().Cookies(); len(cs) > 0 {
			cookie = cs[0]
			if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
				t.Fatal("cookie")
			}
		}
		return w.Body.Bytes()
	}
	call("system/status", "", 401)
	i := Input{Username: "admin", Password: "test-only-generated-" + core.Token(), Token: read(dir + "/setup.token")}
	var out struct{ Data Session }
	json.Unmarshal(call("setup/initialize", string(core.JSON(i)), 200), &out)
	call("setup/initialize", string(core.JSON(i)), 403)
	call("proxy/batch", "{}", 403)
	call("auth/logout", "{}", 403)
	csrf = out.Data.CSRF
	call("proxy/batch", "{}", 422)
	call("proxy/batch", string(core.JSON(Input{Request: core.Request{Settings: core.Settings{Devices: make([]string, 21)}}})), 422)
	writes := len(s.hits["writes"])
	s.probeMu.Lock()
	defer s.probeMu.Unlock()
	call("proxy/batch", `{"Settings":{"Devices":["node"]}}`, 429)
	if len(s.hits["writes"]) != writes {
		t.Fatal("latency used configuration quota")
	}
	i.Username = "viewer"
	call("users", string(core.JSON(i)), 200)
	call("auth/logout", "{}", 200)
	call("auth/me", "", 401)
	json.Unmarshal(call("auth/login", string(core.JSON(i)), 200), &out)
	csrf = out.Data.CSRF
	call("system/status", "", 200)
	call("proxy/batch", "{}", 403)
	call("changes/plan", "{}", 403)
	call("logs", "", 403)
}
