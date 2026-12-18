package core

import (
	"slices"
	"testing"
)

func TestMeshPaths(t *testing.T) {
	rows := []route{{Dev: "eth1", Dst: "10.8.0.0/24"}, {Dev: "eth2", Dst: "10.9.0.0/24", Table: 52}}
	for _, dst := range []string{"192.168.42.0/24", "100.92.3.5", "100.100.100.100", "192.168.23.0/24", "10.8.0.0/16", "default", "0.0.0.0/0", "8.8.8.8", "10.0.0.0/7", "::/0"} {
		rows = append(rows, route{Dev: "tailscale0", Table: "52", Dst: dst})
	}
	states, got := meshPaths(rows, "192.168.23.0/24")
	if !slices.Equal(got, []string{"100.92.3.5/32", "192.168.42.0/24"}) || states["10.8.0.0/16"] != "与本地网段冲突" {
		t.Fatal(got, states)
	}
	_, got = meshPaths(nil, "192.168.23.0/24")
	if len(got) != 0 {
		t.Fatal("stale rules")
	}
}
