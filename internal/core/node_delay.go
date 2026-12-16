package core

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"
	"time"
)

const delayURL = "https://www.gstatic.com/generate_204"

// Give each node an authenticated loopback-only HTTP entry. Mihomo's
// listener.proxy pins the outbound even in global/direct mode. No group
// switching and no reuse of the controller credential as a proxy password.
func delayEntry(port, index int, name, secret string) Settings {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("node-delay/" + name))
	return Settings{Port: port, LAN: "127.56." + strconv.Itoa(index/250) + "." + strconv.Itoa(index%250+1), Password: hex.EncodeToString(mac.Sum(nil))}
}

func delayListeners(listeners []Map, s Settings, p Profile, secret string) []Map {
	for i, n := range p.Proxies {
		entry := delayEntry(s.controllerPort(), i, n.Name, secret)
		listeners = append(listeners, Map{
			"name": "gw-delay-" + strconv.Itoa(i), "type": "http",
			"listen": entry.LAN, "port": entry.Port, "proxy": n.Name,
			"users": []Map{{"username": "gateway", "password": entry.Password}},
		})
	}
	return listeners
}

// Mirrors v2rayN 7.10.1 RealPing. A fresh client per sample prevents
// cross-round reuse. Both GETs share the same transport and total deadline.
func nodeTiming(name string, entry Settings) Timing {
	c := proxyClient(entry, 0)
	c.Transport.(*http.Transport).DisableKeepAlives = false
	defer c.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return pairedTiming(ctx, c, name, delayURL)
}

func pairedTiming(ctx context.Context, c *http.Client, name, endpoint string) Timing {
	result := Timing{Name: name}
	var times [2]int
	for i := range times {
		if i == 1 {
			select {
			case <-ctx.Done():
				return result
			case <-time.After(100 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return result
		}
		begin := time.Now()
		resp, err := c.Do(req)
		if err != nil {
			return result
		}
		_, err = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusNoContent {
			return result
		}
		times[i] = int(time.Since(begin).Milliseconds())
	}
	result.FirstMS, result.SecondMS = times[0], times[1]
	for _, v := range times {
		if v > 0 && (result.Delay == 0 || v < result.Delay) {
			result.Delay = v
		}
	}
	return result
}
