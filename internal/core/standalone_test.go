package core

import (
	"os"
	"testing"
)

func TestStandaloneMesh(t *testing.T) {
	if os.Getenv("GW560_STANDALONE_TEST") != "yes" || !exists(os.Getenv("PATH")+"/tailscale") {
		t.Skip("run tests/integration/standalone.sh")
	}
	j := Journal{}
	if j.Proxy.Enabled || j.Network.Enabled || needsMesh(j.Mesh) || j.Link.Enabled {
		t.Fatal("a fresh configuration must leave the network alone")
	}
	if err := j.monitorLink(); err != nil {
		t.Fatal(err)
	}
	if _, err := meshAction(Request{Op: "mesh/connect", Confirm: "mesh/connect"}); err != nil {
		t.Fatal(err)
	}
	q := Request{Op: "mesh/connect", Confirm: "mesh/connect", Server: "https://mesh.example"}
	for _, v := range []string{"", "https://other.example"} {
		q.AuthorizeServer = v
		if _, err := meshAction(q); err == nil {
			t.Fatal("missing or mismatched consent")
		}
	}
	q.AuthorizeServer = q.Server
	if _, err := meshAction(q); err != nil {
		t.Fatal(err)
	}
	q.AuthorizeServer = ""
	if _, err := meshAction(q); err != nil {
		t.Fatal("reconnect", err)
	}
	q.Server = "https://failed.example"
	q.AuthorizeServer = q.Server
	if _, err := meshAction(q); err == nil {
		t.Fatal("connection failure ignored")
	}
	if prior, _, err := authorizedControl(); err != nil || prior != "https://mesh.example" {
		t.Fatal("failed request changed approval")
	}
	if err := os.WriteFile("/etc/560-gateway/control-url", []byte("https://pinned.example"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := meshAction(q); err == nil {
		t.Fatal("system pin bypassed")
	}
}
