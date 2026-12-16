package api

import (
	"bytes"
	"encoding/json"
	"gateway560/internal/core"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestMeshProfileOffline(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.db.Close() }()
	secret := core.Token()
	server := "https://mesh.example.org"
	p := MeshProfile{Server: server + "/", Tags: []string{"tag:gateway"}, Hostname: "lab", Force: true, Policy: &MeshPolicy{Routes: &[]string{"10.0.0.0/8"}, AcceptRoutes: new(bool)}}
	*p.Policy.AcceptRoutes = true
	call := func(method, role, csrf string, code int, body M) MeshProfile {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+s.host+"/api/v1/mesh/profile", bytes.NewReader(core.JSON(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+s.host)
		req.Header.Set("X-CSRF-Token", csrf)
		sid := core.Token()
		req.AddCookie(&http.Cookie{Name: "gw560", Value: sid})
		s.sessions[core.Hash([]byte(sid))] = Session{Role: role, CSRF: "valid", Until: time.Now().Unix() + 600}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != code || bytes.Contains(w.Body.Bytes(), []byte(secret)) {
			t.Fatalf("%s status=%d or key disclosed", method, w.Code)
		}
		var v struct{ Data MeshProfile }
		if json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatal("bad response")
		}
		return v.Data
	}
	input := M{"Profile": p, "Key": secret}
	call("GET", "viewer", "", 403, nil)
	call("PUT", "viewer", "valid", 403, input)
	call("PUT", "admin", "", 403, input)
	v := call("PUT", "admin", "valid", 200, input)
	if !v.HasKey || v.Revision == "" || v.Server != server {
		t.Fatal("save failed")
	}
	call("PUT", "admin", "valid", 422, input)
	if err = s.db.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(dir + "/gateway.db")
	if err != nil || bytes.Contains(raw, []byte(secret)) {
		t.Fatal("secret in database")
	}
	if st, err := os.Stat(dir + "/mesh-profile.key"); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal("key permissions")
	}
	next, err := New(dir, s.host)
	if err != nil {
		t.Fatal(err)
	}
	s = next
	got := call("GET", "admin", "", 200, nil)
	if got.Revision != v.Revision || !got.HasKey || !got.Force || got.Policy == nil || got.Policy.AcceptRoutes == nil || !*got.Policy.AcceptRoutes || got.Policy.Exit != nil || (*got.Policy.Routes)[0] != "10.0.0.0/8" {
		t.Fatal("lost on restart")
	}
	if k, e := s.savedMeshKey(server, v.Revision); e != nil || k != secret {
		t.Fatal("key not recovered")
	}
	v.Server = "https://other.example.org"
	if _, e := s.savedMeshKey(v.Server, v.Revision); e == nil {
		t.Fatal("wrong control")
	}
	call("PUT", "admin", "valid", 422, M{"Profile": v, "UseSavedKey": true})
	v.Server = server
	v.Hostname = "updated"
	updated := call("PUT", "admin", "valid", 200, M{"Profile": v, "UseSavedKey": true})
	if _, e := s.savedMeshKey(server, v.Revision); e == nil {
		t.Fatal("stale key")
	}
	if k, e := s.savedMeshKey(server, updated.Revision); e != nil || k != secret {
		t.Fatal("key not retained")
	}
	call("DELETE", "admin", "valid", 422, M{"Profile": v})
	if _, err = s.db.Exec("UPDATE mesh_profile SET secret=zeroblob(60)"); err != nil {
		t.Fatal(err)
	}
	if _, e := s.savedMeshKey(server, updated.Revision); e == nil {
		t.Fatal("tampered key")
	}
	cleared := call("PUT", "admin", "valid", 200, M{"Profile": updated})
	if cleared.HasKey {
		t.Fatal("key not removed")
	}
	call("DELETE", "admin", "valid", 200, M{"Profile": cleared})
	if call("GET", "admin", "", 200, nil).Revision != "" {
		t.Fatal("profile not deleted")
	}
}

func TestMeshProfileInput(t *testing.T) {
	for _, v := range []string{"https://mesh.example.org:443", "https://[2001:db8::8]:8443", ""} {
		if !validControl(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"http://mesh.example.org", "https://user@mesh.invalid", "https://mesh.invalid/path", "https://mesh.invalid?key=secret", "https://mesh.invalid:99999", "https://-invalid", "https://[bad]"} {
		if validControl(v) {
			t.Fatal("unexpected accepted control")
		}
	}
	for _, p := range []MeshProfile{{Hostname: "two names"}, {Tags: []string{"bad"}}, {Policy: &MeshPolicy{Routes: &[]string{"8.8.8.0/24"}}}, {Policy: &MeshPolicy{Routes: &[]string{"10.0.0.1/8"}}}} {
		if p.validate() == nil {
			t.Fatal("unexpected accepted input")
		}
	}
}
