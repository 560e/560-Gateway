package core

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Timed elements are kernel-maintained data. Retain each set definition
// and every rule in the ownership fingerprint, excluding only its live rows.
var meterBody = regexp.MustCompile("(?ms)(^\\s*set gw_(?:up|down)[46] \\{[^{}]*?)\\s+elements = \\{[^{}]*\\}(\\s*\\})")

func rulesHash(b []byte) string {
	return Hash(meterBody.ReplaceAll(b, []byte("$1$2")))
}
func meterRules(iface, match, private string, v int) string {
	family := "ip"
	if v == 6 {
		family = "ip6"
	}
	return fmt.Sprintf(
		" set gw_up%[1]d { type ipv%[1]d_addr; flags dynamic,timeout; size 4096; timeout 1h; counter; }\n"+
			" set gw_down%[1]d { type ipv%[1]d_addr; flags dynamic,timeout; size 4096; timeout 1h; counter; }\n"+
			" chain met_in%[1]d { type filter hook prerouting priority -151; policy accept; iifname %[2]q %[3]s saddr %[4]s %[3]s daddr != %[5]s update @gw_up%[1]d { %[3]s saddr }; }\n"+
			" chain met_out%[1]d { type filter hook postrouting priority 90; policy accept; oifname %[2]q %[3]s daddr %[4]s %[3]s saddr != %[5]s update @gw_down%[1]d { %[3]s daddr }; }\n", v, iface, family, match, private)
}

type Meter struct {
	IP, Source       string
	Upload, Download uint64
}

func meterView(lan, mesh Settings) []Meter {
	out := map[string]*Meter{}
	alias := map[string]string{}
	for _, p := range mesh.Bindings {
		if p.V6 != "" {
			alias[p.V6] = p.V4
		}
	}
	read := func(source, table string, version string) {
		for _, direction := range []string{"up", "down"} {
			b, e := Run(2, "nft", "-j", "list", "set", "inet", table, "gw_"+direction+version)
			var data struct {
				Nftables []struct {
					Set struct {
						Elem []struct {
							Elem struct {
								Val     string
								Counter struct{ Bytes uint64 }
							}
						}
					}
				}
			}
			if e != nil || json.Unmarshal(b, &data) != nil {
				continue
			}
			for _, set := range data.Nftables {
				for _, item := range set.Set.Elem {
					ip := item.Elem.Val
					if x := alias[ip]; x != "" {
						ip = x
					}
					if ip == "" || strings.ContainsAny(ip, "\r\n") {
						continue
					}
					if out[ip] == nil {
						out[ip] = &Meter{IP: ip, Source: source}
					}
					if direction == "up" {
						out[ip].Upload += item.Elem.Counter.Bytes
					} else {
						out[ip].Download += item.Elem.Counter.Bytes
					}
				}
			}
		}
	}
	if lan.Enabled {
		read("LAN", "gateway560", "4")
	}
	if mesh.Enabled {
		read("Mesh", "gw560_link", "4")
		read("Mesh", "gw560_link", "6")
	}
	rows := make([]Meter, 0, len(out))
	for _, item := range out {
		rows = append(rows, *item)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Upload+rows[i].Download > rows[j].Upload+rows[j].Download })
	return rows
}
