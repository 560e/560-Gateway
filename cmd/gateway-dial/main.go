//go:build linux

package main

import (
	"context"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

const binary = "/usr/lib/560-gateway/mihomo"

func target(cfg map[string]any) (string, []byte) {
	nodes, _ := cfg["proxies"].([]any)
	if cfg["tcp-concurrent"] != true || len(nodes) != 1 {
		return "", nil
	}
	n, _ := nodes[0].(map[string]any)
	if n["type"] != "vless" || n["tls"] != false || n["network"] != "tcp" || n["smux"] != nil || n["reality-opts"] != nil || n["flow"] != nil {
		return "", nil
	}
	host, _ := n["server"].(string)
	ip, err := netip.ParseAddr(host)
	port, _ := n["port"].(int)
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || port <= 0 || port > 65535 {
		return "", nil
	}
	for _, r := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4"} {
		if netip.MustParsePrefix(r).Contains(ip) {
			return "", nil
		}
	}
	id, _ := n["uuid"].(string)
	token, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil || len(token) != 16 {
		return "", nil
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), append([]byte{0}, token...)
}
func prepare(path string) (*net.TCPListener, string) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, ""
	}
	var cfg map[string]any
	if yaml.Unmarshal(b, &cfg) != nil {
		return nil, ""
	}
	addr, key := target(cfg)
	if addr == "" {
		return nil, ""
	}
	l, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		return nil, ""
	}
	n := cfg["proxies"].([]any)[0].(map[string]any)
	n["server"] = "127.0.0.1"
	n["port"] = l.Addr().(*net.TCPAddr).Port
	fast := n["tfo"] == true
	delete(n, "tfo")
	b, e = yaml.Marshal(cfg)
	if e != nil {
		l.Close()
		return nil, ""
	}
	f, e := os.CreateTemp("", "gateway-*.yaml")
	if e != nil {
		l.Close()
		return nil, ""
	}
	_, e = f.Write(b)
	if f.Close() != nil || e != nil {
		l.Close()
		os.Remove(f.Name())
		return nil, ""
	}
	d := net.Dialer{KeepAlive: 15 * time.Second, Control: func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) {
			// Let the route determine MSS. Request quick ACKs on this socket only.
			syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, syscall.TCP_QUICKACK, 1)
			if fast {
				syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, unix.TCP_FASTOPEN_CONNECT, 1)
			}
		})
	}}
	p := &pool{token: key, dial: func(ctx context.Context) (net.Conn, error) { return d.DialContext(ctx, "tcp4", addr) }}
	go p.serve(l)
	return l, f.Name()
}
func run() error {
	args := os.Args[1:]
	if len(args) != 4 || args[0] != "-d" || args[2] != "-f" || os.Geteuid() == 0 {
		return syscall.EINVAL
	}
	if _, err := os.Stat("/run/560-gateway/lightweight"); err == nil {
		os.Setenv("GOMEMLIMIT", "80MiB")
		os.Setenv("GOMAXPROCS", "2")
		var limit unix.Rlimit
		if err = unix.Getrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
			return err
		}
		limit.Max = min(limit.Max, 2048)
		limit.Cur = min(limit.Cur, limit.Max)
		if err = unix.Setrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
			return err
		}
	}
	l, file := prepare(args[3])
	data, err := os.ReadFile(args[3])
	if err != nil {
		return err
	}
	var cfg struct {
		Listeners []struct{ Type, Device string }
	}
	if err = yaml.Unmarshal(data, &cfg); err != nil {
		return err
	}
	var tun *os.File
	for _, in := range cfg.Listeners {
		if in.Type != "tun" || in.Device != "gw560tun" {
			continue
		}
		tun, err = os.OpenFile("/dev/net/tun", os.O_RDWR, 0)
		if err != nil {
			return err
		}
		defer tun.Close()
		req, err := unix.NewIfreq(in.Device)
		if err != nil {
			return err
		}
		req.SetUint16(unix.IFF_TUN | unix.IFF_NO_PI)
		if err = unix.IoctlIfreq(int(tun.Fd()), unix.TUNSETIFF, req); err != nil {
			return err
		}
		break
	}
	if l == nil && tun == nil {
		return syscall.Exec(binary, append([]string{binary}, args...), os.Environ())
	}
	if l != nil {
		defer l.Close()
		defer os.Remove(file)
	} else {
		file = args[3]
	}
	child := exec.Command(binary, "-d", args[1], "-f", file)
	if tun != nil {
		child.ExtraFiles = []*os.File{tun}
	}
	child.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	return child.Run()
}
func main() {
	if run() != nil {
		os.Exit(1)
	}
}
