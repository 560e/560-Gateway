//go:build linux

package core

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestRealPingPair(t *testing.T) {
	for _, failure := range []bool{false, true} {
		var mu sync.Mutex
		var calls []string
		var started []time.Time
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			calls = append(calls, r.RemoteAddr)
			started = append(started, time.Now())
			if len(calls) == 2 && failure {
				w.WriteHeader(502)
				return
			}
			if len(calls) == 1 {
				time.Sleep(30 * time.Millisecond)
			} else {
				time.Sleep(5 * time.Millisecond)
			}
			w.WriteHeader(204)
		}))
		got := pairedTiming(context.Background(), srv.Client(), "node", srv.URL)
		srv.Close()
		mu.Lock()
		if len(calls) != 2 || calls[0] != calls[1] || started[1].Sub(started[0]) < 130*time.Millisecond {
			t.Fatal(calls, started)
		}
		mu.Unlock()
		if failure {
			if got.Delay != 0 {
				t.Fatal(got)
			}
		} else if got.Delay <= 0 || got.Delay != min(got.FirstMS, got.SecondMS) {
			t.Fatal(got)
		}
	}
}
func TestDelayBindings(t *testing.T) {
	p := Profile{Proxies: []Node{{Name: "one"}, {Name: "two"}}}
	listeners := delayListeners(nil, Settings{}, p, "key")
	if len(listeners) != 2 {
		t.Fatal(len(listeners))
	}
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		a := delayEntry(9090, i, strconv.Itoa(i), "key")
		if !net.ParseIP(a.LAN).IsLoopback() || seen[a.LAN] {
			t.Fatal(i)
		}
		seen[a.LAN] = true
		if i < 2 && listeners[i]["proxy"] != p.Proxies[i].Name {
			t.Fatal(i)
		}
	}
	if delayEntry(9090, 0, "one", "key").Password == delayEntry(9090, 0, "two", "key").Password {
		t.Fatal("shared password")
	}
}
