package core

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/quic-go/quic-go"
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
		if n.UDP {
			// Same loopback address and port as the TCP probe. The UDP
			// tunnel is restricted to one target and pinned to this node.
			listeners = append(listeners, Map{
				"name": "gw-quic-" + strconv.Itoa(i), "type": "tunnel", "network": []string{"udp"},
				"listen": entry.LAN, "port": entry.Port, "proxy": n.Name, "target": "www.gstatic.com:443",
			})
		}
		listeners = append(listeners, Map{
			"name": "gw-delay-" + strconv.Itoa(i), "type": "http",
			"listen": entry.LAN, "port": entry.Port, "proxy": n.Name,
			"users": []Map{{"username": "gateway", "password": entry.Password}},
		})
	}
	return listeners
}

func probeQUIC(entry Settings) string {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	conn, err := quic.DialAddr(ctx, net.JoinHostPort(entry.LAN, strconv.Itoa(entry.Port)), &tls.Config{
		ServerName: "www.gstatic.com", NextProtos: []string{"h3"},
	}, &quic.Config{DisablePathMTUDiscovery: true, InitialPacketSize: 1200})
	if err != nil {
		return "failed"
	}
	defer conn.CloseWithError(0, "")
	if conn.ConnectionState().TLS.NegotiatedProtocol != "h3" {
		return "failed"
	}
	return "ok"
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
			var verification *tls.CertificateVerificationError
			var invalid x509.CertificateInvalidError
			if errors.As(err,&verification) || errors.As(err,&invalid) {
				result.GoogleTLS=&TLSReport{}
			}
			return result
		}
		if endpoint==delayURL && resp.TLS!=nil && len(resp.TLS.VerifiedChains)>0 && len(resp.TLS.VerifiedChains[0])>0 {
			result.GoogleTLS=describeTLS(resp.TLS.VerifiedChains[0][0])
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
