package core

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestRouterAnnouncement(t *testing.T) {
	r := raRouter{index: 2, ip: netip.MustParseAddr("fe80::12"), mac: [6]byte{2, 1, 2, 3, 4, 5}}
	for _, ttl := range []uint16{raSeconds, 0} {
		b := r.packet(ttl)
		if len(b) != 48 || b[0] != 134 || (ttl > 0) != (b[5] == 8) || binary.BigEndian.Uint16(b[6:]) != ttl || b[16] != 1 || b[17] != 1 || string(b[18:24]) != string(r.mac[:]) || b[24] != 25 || b[25] != 3 || binary.BigEndian.Uint32(b[28:]) != uint32(ttl) || string(b[32:]) != string(r.ip.AsSlice()) {
			t.Fatal(b)
		}
	}
}
func TestRouterConflicts(t *testing.T) {
	normal := route{Gateway: "fe80::1", Pref: "medium"}
	if upstreamRA([]route{normal}) != "" {
		t.Fatal("medium preference")
	}
	for _, rows := range [][]route{nil, {normal, normal}, {{Gateway: "fe80::2", Pref: "high"}}, {{Gateway: "192.0.2.1"}}} {
		if upstreamRA(rows) == "" {
			t.Fatal(rows)
		}
	}
	if _, e := networkSettings(Settings{Enabled: true, AutoIPv6: true}); e == nil {
		t.Fatal("missing prerequisites")
	}
	if r, _ := routerCandidate(Settings{IPv6: true, Gateway: true, Enabled: true, SmartDNS: true, DNS: true}); r.index != 0 {
		t.Fatal("opt-in required")
	}
}
