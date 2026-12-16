// Run only in the private network and mount namespaces created in recovery.sh.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"gateway560/internal/core"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"time"
)

const origin = "http://127.0.0.1:46080"

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	if os.Getenv("GW560_ISOLATED") != "1" {
		panic("lab required")
	}
	for _, kind := range []string{"net", "mnt"} {
		p, e := os.Readlink("/proc/self/ns/" + kind)
		check(e)
		host, e := os.Readlink("/proc/1/ns/" + kind)
		check(e)
		if p == host {
			panic("namespace required")
		}
	}
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 10 * time.Second}
	var csrf string
	call := func(path string, body any) core.Map {
		method := "POST"
		if body == nil {
			method = "GET"
		}
		r, e := http.NewRequest(method, origin+"/api/v1/"+path, bytes.NewReader(core.JSON(body)))
		check(e)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		res, e := client.Do(r)
		check(e)
		defer res.Body.Close()
		var reply struct {
			OK   bool
			Data json.RawMessage
		}
		check(json.NewDecoder(res.Body).Decode(&reply))
		if !reply.OK {
			panic(fmt.Sprintf("%s returned %d", path, res.StatusCode))
		}
		var result core.Map
		if len(reply.Data) > 0 && reply.Data[0] == '{' {
			check(json.Unmarshal(reply.Data, &result))
		}
		return result
	}
	token, e := os.ReadFile(core.Web + "/setup.token")
	check(e)
	login := call("setup/initialize", core.Map{"Username": "lab-admin", "Password": core.Token(), "Token": string(bytes.TrimSpace(token))})
	csrf = login["CSRF"].(string)
	res, e := client.Get(origin + "/api/v1/events")
	check(e)
	row := make([]byte, len("event: metrics"))
	_, e = io.ReadFull(res.Body, row)
	check(e)
	res.Body.Close()
	if string(row) != "event: metrics" {
		panic("no live metrics")
	}
	rev := call("changes/current", nil)["revision"]
	req := core.Map{"expected_revision": rev, "Settings": core.Settings{Kind: "network", Enabled: true, IPv4: true, NAT: true, LAN: "192.168.18.2", Interface: "gwtest", CIDR: "192.168.18.0/24", Clients: []core.Device{{IP: "192.168.18.7", Policy: "direct"}}}}
	plan := call("changes/plan", req)
	tx := func(action, status string) {
		p := call("changes/"+plan["id"].(string)+"/"+action, core.Map{"Digest": plan["digest"], "expected_revision": rev})
		if p["status"] != status {
			panic("transaction mismatch")
		}
	}
	preflight := call("system/preflight", nil)
	if len(preflight["checks"].([]any)) < 8 {
		panic("missing capability checks")
	}
	// Keep a second authenticated HTTP connection idle across apply.
	stale := http.Client{Jar: jar, Transport: &http.Transport{}, Timeout: 8 * time.Second}
	before, e := stale.Get(origin + "/api/v1/auth/me")
	check(e)
	_, e = io.Copy(io.Discard, before.Body)
	check(e)
	before.Body.Close()
	tx("apply", "awaiting_confirm")
	verify, e := http.NewRequest("POST", origin+"/api/v1/changes/"+plan["id"].(string)+"/confirm", bytes.NewReader(core.JSON(core.Map{"Digest": plan["digest"], "expected_revision": rev, "ConnectedAt": int64(9223372036854775807)})))
	check(e)
	verify.Header.Set("Origin", origin)
	verify.Header.Set("Content-Type", "application/json")
	verify.Header.Set("X-CSRF-Token", csrf)
	denied, e := stale.Do(verify)
	check(e)
	denied.Body.Close()
	if denied.StatusCode != 428 {
		panic(fmt.Sprintf("old connection status %d", denied.StatusCode))
	}
	fmt.Println("Preflight returned checks. Old connection refused despite client timestamp.")
	client.CloseIdleConnections()
	tx("confirm", "committed")
	pass := core.Token()
	archive := call("backups", core.Map{"Encrypted": true, "Passphrase": pass})
	rev = call("changes/current", nil)["revision"]
	plan = call("restore/plan", core.Map{"Archive": archive["Archive"], "Passphrase": pass, "Section": "network", "expected_revision": rev})
	tx("rollback", "rolled_back")
	call("system/safe-mode", core.Map{"Confirm": "safe-mode"})
	rev = call("changes/current", nil)["revision"]
	req["expected_revision"] = rev
	plan = call("changes/plan", req)
	tx("apply", "awaiting_confirm")
	// Simulate the loss of forwarding on this isolated interface.
	check(os.WriteFile("/proc/sys/net/ipv4/conf/gwtest/forwarding", []byte("0"), 0600))
	for n := 0; n < 12; n++ {
		time.Sleep(time.Second)
		if call("changes/current", nil)["status"] == "rolled_back" {
			break
		}
	}
	if call("changes/current", nil)["status"] != "rolled_back" {
		panic("no recovery on broken forwarding")
	}
	fmt.Println("Recovery daemon rolled back loss of forwarding before deadline.")
	if call("changes/current", nil)["network"].(map[string]any)["settings"].(map[string]any)["Enabled"] != false {
		panic("safe mode")
	}
	fmt.Println("Web + agent: initialization, SSE, network apply/confirm, encrypted backup, restore plan, safe mode passed")
}
