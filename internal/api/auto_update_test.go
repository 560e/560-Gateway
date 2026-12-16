package api

import (
	"gateway560/internal/core"
	"testing"
)

func TestUpdatePolicy(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	const path = "components/mihomo/auto"
	toggle := func(name string) {
		if _, e := s.route("POST", path, Input{Name: name, Request: core.Request{Confirm: path}}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := s.route("POST", path, Input{Name: "on"}); e == nil {
		t.Fatal("missing confirmation")
	}
	if _, e := s.route("POST", "components/dns/auto", Input{Name: "on", Request: core.Request{Confirm: "components/dns/auto"}}); e == nil {
		t.Fatal("unsupported")
	}
	p, e := s.componentPolicies()
	if e != nil || len(p) != 2 || p["mihomo"].Auto || p["tailscale"].Auto {
		t.Fatal(p, e)
	}
	toggle("on")
	s.db.Close()
	s, err = New(dir, "127.0.0.1:56080")
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	s.db.Exec("UPDATE component_policy SET tag='v1.19.35' WHERE name='mihomo'")
	installed := map[string]any{"mihomo": "Mihomo Meta v1.19.34 linux amd64", "targets": map[string]any{"mihomo": "v1.19.35"}}
	calls := 0
	fake := func(q core.Request) (any, error) {
		switch q.Op {
		case "components":
			return installed, nil
		case "status":
			return map[string]any{"revision": float64(7)}, nil
		case "component/update":
			calls++
			if q.Digest != "v1.19.35" || q.ID != "mihomo" || q.Expected != 7 || q.Confirm != "components/mihomo/update" {
				t.Fatal(q.Op)
			}
			return map[string]any{"mihomo": "v1.19.35"}, nil
		}
		t.Fatal(q.Op)
		return nil, nil
	}
	s.maintainComponent("mihomo", "day1", fake)
	s.maintainComponent("mihomo", "day1", fake)
	p, e = s.componentPolicies()
	if calls != 1 || e != nil || p["mihomo"].Result != "已自动更新" {
		t.Fatal(calls, p, e)
	}
	toggle("off")
	s.maintainComponent("mihomo", "day2", fake)
	toggle("on")
	for _, tag := range []string{"v1.19.34", "v1.19.33", "v1.19.36-beta", ""} {
		s.db.Exec("UPDATE component_policy SET tag=? WHERE name='mihomo'", tag)
		s.maintainComponent("mihomo", "day3"+tag, fake)
	}
	if calls != 1 {
		t.Fatal("unexpected install")
	}
}

func TestManualReleaseTarget(t *testing.T) {
	v := map[string]any{"mihomo": "Mihomo Meta v1.19.34 linux", "targets": map[string]any{"mihomo": "v1.19.34"}}
	policies := map[string]componentPolicy{"mihomo": {Tag: "v1.19.36"}}
	annotatePolicies(policies, v)
	if !policies["mihomo"].Newer || policies["mihomo"].Available != "v1.19.36" {
		t.Fatal("stable release unavailable")
	}
	v["targets"] = map[string]any{"mihomo": "v1.19.35"}
	annotatePolicies(policies, v)
	if policies["mihomo"].Available != "v1.19.36" {
		t.Fatal("wrong target")
	}
	v["mihomo"] = "v1.19.36"
	annotatePolicies(policies, v)
	if policies["mihomo"].Newer || policies["mihomo"].Available != "" {
		t.Fatal("reinstall or downgrade offered")
	}
}
