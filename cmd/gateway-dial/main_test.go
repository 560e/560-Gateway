//go:build linux

package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestOnlyEligibleNode(t *testing.T) {
	n := map[string]any{"server": "1.1.1.1", "port": 443, "type": "vless", "network": "tcp", "tls": false, "uuid": "00000000-0000-4000-9000-000000000001"}
	cfg := map[string]any{"tcp-concurrent": true, "proxies": []any{n}}
	if addr, key := target(cfg); addr != "1.1.1.1:443" || len(key) != 17 {
		t.Fatal("not enabled")
	}
	for key, v := range map[string]any{"type": "http", "network": "ws", "tls": true, "server": "127.0.0.1", "smux": true, "uuid": "bad"} {
		a, ok := n[key]
		n[key] = v
		if addr, _ := target(cfg); addr != "" {
			t.Fatal(key)
		}
		if ok {
			n[key] = a
		} else {
			delete(n, key)
		}
	}
	cfg["tcp-concurrent"] = false
	if addr, _ := target(cfg); addr != "" {
		t.Fatal("disabled")
	}
}
func TestSlowHandshake(t *testing.T) {
	var calls atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	done := make(chan struct{})
	c, e := race(ctx, func(ctx context.Context) (net.Conn, error) {
		if calls.Add(1) == 1 {
			<-ctx.Done()
			close(done)
			return nil, ctx.Err()
		}
		return a, nil
	}, time.Millisecond*10)
	if e != nil || c != a {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("loser not cancelled")
	}
}
func TestRelaySinglePayload(t *testing.T) {
	listen := func() *net.TCPListener {
		l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { l.Close() })
		return l
	}
	remote, local := listen(), listen()
	p := &pool{token: bytes.Repeat([]byte{1}, 17), dial: func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", remote.Addr().String())
	}}
	go p.serve(local)
	payload := append(bytes.Clone(p.token), bytes.Repeat([]byte{2}, 64000)...)
	for i := 0; i < 2; i++ {
		c, e := net.Dial("tcp", local.Addr().String())
		if e != nil {
			t.Fatal(e)
		}
		until := time.Now().Add(time.Second * 3)
		c.SetDeadline(until)
		remote.SetDeadline(until)
		c.Write(payload)
		c.(*net.TCPConn).CloseWrite()
		r, e := remote.AcceptTCP()
		if e != nil {
			t.Fatal(e)
		}
		r.SetDeadline(until)
		got, e := io.ReadAll(r)
		if e != nil || !bytes.Equal(got, payload) {
			t.Fatal(e, len(got))
		}
		r.Write([]byte("ok"))
		r.Close()
		reply, e := io.ReadAll(c)
		c.Close()
		if e != nil || string(reply) != "ok" {
			t.Fatal(e)
		}
	}
}

func TestExpiredSocketDiscarded(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	other, peer := net.Pipe()
	defer peer.Close()
	defer other.Close()
	p := pool{spare: a, expires: time.Now().Add(-time.Minute), dial: func(context.Context) (net.Conn, error) { return other, nil }}
	c, e := p.get()
	if e != nil || c != other {
		t.Fatal(e)
	}
	b.SetReadDeadline(time.Now().Add(time.Second))
	if _, e = b.Read(make([]byte, 1)); e != io.EOF {
		t.Fatalf("stale socket stayed open: %v", e)
	}
}
