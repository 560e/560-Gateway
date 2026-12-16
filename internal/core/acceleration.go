package core

import (
	"errors"
	"io"
	"net/http"
	"time"
)

// Unset profiles use the same defaults on first start, restore and edit.
// A non-nil profile, including an explicit opt-out, always wins.
func accelerationSettings(a *Acceleration) *Acceleration {
	if a != nil {
		return a
	}
	return &Acceleration{Enabled: true, Concurrent: true, CacheDNS: true, KeepAlive: true}
}

// Apply only to the generated profile. Do not rewrite subscriptions or host DNS.
func accelerate(m map[string]any, a *Acceleration) error {
	a = accelerationSettings(a)
	if !a.Enabled {
		return nil
	}
	switch a.Multiplex {
	case "", "smux", "yamux", "h2mux":
	default:
		return Invalid
	}
	m["tcp-concurrent"] = a.Concurrent
	if a.KeepAlive {
		m["disable-keep-alive"] = false
		m["keep-alive-idle"] = 30
		m["keep-alive-interval"] = 15
	}
	if a.CacheDNS {
		dns, ok := m["dns"].(Map)
		if !ok {
			dns = Map{"enable": true, "nameserver": []string{"system"}, "ipv6": false, "use-hosts": false}
			m["dns"] = dns
		}
		dns["cache-algorithm"] = "arc"
	}
	nodes, _ := m["proxies"].([]any)
	for _, raw := range nodes {
		n, ok := raw.(map[string]any)
		if !ok || n["type"] != "vless" || (n["network"] != "" && n["network"] != "tcp") {
			continue
		}
		if a.FastOpen {
			n["tfo"] = true
		}
		if a.Multiplex != "" {
			n["smux"] = Map{"enabled": true, "protocol": a.Multiplex, "max-connections": 4, "min-streams": 4}
		}
	}
	return nil
}

const downloadBytes = 2000000

func measureDownload(p Settings) (Map, error) {
	c := proxyClient(p, 20*time.Second)
	start := time.Now()
	r, err := c.Get("https://speed.cloudflare.com/__down?bytes=2000000")
	if err != nil {
		return nil, errors.New("下载测试连接失败或超时")
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return nil, errors.New("测速站暂不可用")
	}
	first := time.Since(start)
	n, err := io.Copy(io.Discard, io.LimitReader(r.Body, downloadBytes+1))
	elapsed := time.Since(start)
	if err != nil || n != downloadBytes {
		return nil, errors.New("下载不完整，请重试")
	}
	return Map{"Mbps": float64(n) * 8 / elapsed.Seconds() / 1e6, "Bytes": n, "FirstMS": first.Milliseconds(), "TotalMS": elapsed.Milliseconds()}, nil
}
