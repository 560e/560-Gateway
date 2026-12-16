//go:build linux

// gateway-dial runs next to Mihomo as the unprivileged proxy user.
// Only TCP handshakes may overlap. Never replay a VLESS request.
package main

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"time"
)

const (
	spareLifetime = 18 * time.Second
	hedgeDelay    = 115 * time.Millisecond
)

type connector func(context.Context) (net.Conn, error)

func race(ctx context.Context, dial connector, delay time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		c   net.Conn
		err error
	}
	out := make(chan result)
	attempt := func() {
		c, err := dial(ctx)
		select {
		case out <- result{c, err}:
		case <-ctx.Done():
			if c != nil {
				c.Close()
			}
		}
	}
	go attempt()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	launched, pending := 1, 1
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			if launched == 1 {
				go attempt()
				launched++
				pending++
			}
		case r := <-out:
			pending--
			if r.err == nil {
				return r.c, nil
			}
			if pending == 0 {
				return nil, r.err
			}
		}
	}
}

type pool struct {
	dial    connector
	token   []byte
	mu      sync.Mutex
	spare   net.Conn
	expiry  *time.Timer
	expires time.Time
	filling bool
}

func healthy(c net.Conn) bool {
	tcp, ok := c.(*net.TCPConn)
	if !ok {
		return false
	}
	raw, err := tcp.SyscallConn()
	if err != nil {
		return false
	}
	var ready bool
	err = raw.Control(func(fd uintptr) {
		var b [1]byte
		_, _, e := syscall.Recvfrom(int(fd), b[:], syscall.MSG_PEEK|syscall.MSG_DONTWAIT)
		ready = e == syscall.EAGAIN
	})
	return err == nil && ready
}
func (p *pool) get() (net.Conn, error) {
	p.mu.Lock()
	c := p.spare
	p.spare = nil
	if p.expiry != nil {
		p.expiry.Stop()
		p.expiry = nil
	}
	expired := !time.Now().Before(p.expires)
	p.mu.Unlock()
	if c != nil {
		if !expired && healthy(c) {
			return c, nil
		}
		c.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return race(ctx, p.dial, hedgeDelay)
}

// Warm a single socket after a successful request. Never poll an idle node.
func (p *pool) warm() {
	p.mu.Lock()
	if p.filling || p.spare != nil {
		p.mu.Unlock()
		return
	}
	p.filling = true
	p.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 650*time.Millisecond)
		defer cancel()
		c, err := race(ctx, p.dial, hedgeDelay)
		p.mu.Lock()
		defer p.mu.Unlock()
		p.filling = false
		if err != nil {
			return
		}
		p.spare = c
		p.expires = time.Now().Add(spareLifetime)
		p.expiry = time.AfterFunc(spareLifetime, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.spare == c {
				p.spare = nil
				p.expiry = nil
				c.Close()
			}
		})
	}()
}
func (p *pool) forward(in *net.TCPConn) error {
	defer in.Close()
	header := make([]byte, 4096)
	in.SetReadDeadline(time.Now().Add(5 * time.Second))
	n, err := io.ReadAtLeast(in, header, len(p.token))
	if err != nil || subtle.ConstantTimeCompare(header[:len(p.token)], p.token) != 1 {
		return errors.New("invalid header")
	}
	in.SetReadDeadline(time.Time{})
	c, err := p.get()
	if err != nil {
		return err
	}
	defer c.Close()
	out := c.(*net.TCPConn)
	out.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err = out.Write(header[:n]); err != nil {
		return err
	}
	out.SetWriteDeadline(time.Time{})
	p.warm()
	done := make(chan struct{}, 1)
	go func() {
		_, err := io.Copy(out, in)
		if err != nil {
			out.Close()
		} else {
			out.CloseWrite()
			out.SetReadDeadline(time.Now().Add(2 * time.Minute))
		}
		done <- struct{}{}
	}()
	io.Copy(in, out)
	in.CloseWrite()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	return nil
}
func (p *pool) serve(l *net.TCPListener) {
	slots := make(chan struct{}, 512)
	for {
		c, err := l.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		select {
		case slots <- struct{}{}:
			go func() { defer func() { <-slots }(); p.forward(c) }()
		default:
			c.Close()
		}
	}
}
