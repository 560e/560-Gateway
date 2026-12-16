// Traffic fixture for the isolated laboratory only. Uses documentation addresses.
package main

import (
	"encoding/base64"
	"fmt"
	"gateway560/internal/core"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"time"
)

const target = "198.51.100.8:8181"

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	if os.Getenv("GW560_ISOLATED") != "1" {
		os.Exit(2)
	}
	switch os.Args[1] {
	case "lan":
		b, e := core.Generate(core.Settings{Transparent: true, DNSPort: 11053, ProxyDNS: "1.1.1.1", Mode: "rule", YAML: "proxies: []", Port: 17890, LAN: "192.168.18.2", Interface: "gwtest", CIDR: "192.168.18.0/24", Devices: []string{"192.168.18.7"}, Password: os.Getenv("LAB_PASS")}, core.Token())
		must(e)
		os.Stdout.Write(b)
	case "mixed":
		u, e := url.Parse("http://192.168.18.2:17890")
		must(e)
		if os.Args[2] != "anonymous" {
			u.User = url.UserPassword("gateway", os.Getenv("LAB_PASS"))
		}
		cl := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u)}}
		res, e := cl.Get("http://198.51.100.8:8182")
		ok := false
		if e == nil {
			defer res.Body.Close()
			data, _ := io.ReadAll(res.Body)
			ok = string(data) == "fixture"
		}
		if ok != (os.Args[2] == "success") {
			panic("unexpected LAN access result")
		}
		fmt.Println("LAN mixed", os.Args[2], "as expected")
	case "render":
		s := core.Settings{Interface: "gwtest", LAN: "192.168.18.2", Devices: []string{"192.168.18.7"}, CIDR: "192.168.18.0/24", IPv4: true, Failure: "block"}
		if len(os.Args) > 2 {
			s.Failure = os.Args[2]
			s.NAT = true
		}
		rules, e := core.Render(s, core.Resources{Mark: 1, Table: 10560, Priority: 1560}, nil, len(os.Args) == 2)
		must(e)
		fmt.Print(rules)
	case "origin":
		feeds := http.NewServeMux()
		feeds.HandleFunc("/vless", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, base64.StdEncoding.EncodeToString([]byte("vless://11111111222243338444555555555555@example.org:443?security=tls#Lab")))
		})
		feeds.HandleFunc("/provider", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "proxies: [{name: origin, type: http, server: origin.test, port: 8182}]")
		})
		feeds.HandleFunc("/config", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `proxy-providers:
  lab: {type: http, url: http://192.168.18.1/provider}
proxy-groups: [{name: choice, type: select, use: [lab]}]
rules: ['MATCH,choice']`)
		})
		feeds.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "http://127.0.0.1/local", 302) })
		feeds.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, core.Max+1)) })
		go func() { must(http.ListenAndServe("192.168.18.1:80", feeds)) }()
		srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "fixture") }))
		srv.Listener.Close()
		var err error
		srv.Listener, err = net.Listen("tcp", "198.51.100.8:8182")
		must(err)
		srv.Start()
		defer srv.Close()
		u, e := net.ListenPacket("udp4", target)
		must(e)
		go func() {
			for {
				b := make([]byte, 32)
				n, addr, e := u.ReadFrom(b)
				must(e)
				fmt.Println("origin UDP source", addr)
				u.WriteTo(b[:n], addr)
			}
		}()
		l, e := net.Listen("tcp4", target)
		must(e)
		for {
			c, e := l.Accept()
			must(e)
			fmt.Println("origin TCP source", c.RemoteAddr())
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	case "client":
		for _, proto := range []string{"tcp4", "udp4"} {
			c, e := net.DialTimeout(proto, target, 2*time.Second)
			if e == nil {
				defer c.Close()
				c.SetDeadline(time.Now().Add(2 * time.Second))
				_, e = c.Write([]byte("gw560"))
				if e == nil {
					b := make([]byte, 5)
					_, e = io.ReadFull(c, b)
					if e == nil && string(b) != "gw560" {
						panic("mismatch")
					}
				}
			}
			if os.Args[2] == "success" {
				must(e)
			} else if e == nil {
				panic("unexpected forwarding")
			}
			fmt.Println(proto, os.Args[2], "as expected")
		}
	}
}
