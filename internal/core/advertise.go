package core

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"syscall"
	"time"
)

const raPath = "/run/560-gateway/ipv6-announcement"
const raSeconds = 36

type raRouter struct {
	index int
	ip    netip.Addr
	mac   [6]byte
}

// Advertise only our own next hop and DNS. The upstream remains responsible
// for prefixes, address assignment and MTU. Zero withdraws only our entries.
func (r raRouter) packet(lifetime uint16) []byte {
	p := make([]byte, 48)
	p[0] = 134
	if lifetime != 0 {
		p[5] = 0x08
	} // RFC 4191 high preference
	binary.BigEndian.PutUint16(p[6:], lifetime)
	p[16], p[17] = 1, 1
	copy(p[18:24], r.mac[:])
	p[24], p[25] = 25, 3
	binary.BigEndian.PutUint32(p[28:], uint32(lifetime))
	copy(p[32:], r.ip.AsSlice())
	return p
}

func (r raRouter) send(lifetime uint16) error {
	if r.index <= 0 || !r.ip.Is6() || !r.ip.IsLinkLocalUnicast() {
		return Invalid
	}
	fd, err := syscall.Socket(syscall.AF_INET6, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.IPPROTO_ICMPV6)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	for opt, v := range map[int]int{syscall.IPV6_MULTICAST_IF: r.index, syscall.IPV6_MULTICAST_HOPS: 255, syscall.IPV6_MULTICAST_LOOP: 0} {
		if err = syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, opt, v); err != nil {
			return err
		}
	}
	if err = syscall.Bind(fd, &syscall.SockaddrInet6{Addr: r.ip.As16(), ZoneId: uint32(r.index)}); err != nil {
		return err
	}
	dst := &syscall.SockaddrInet6{Addr: netip.MustParseAddr("ff02::1").As16(), ZoneId: uint32(r.index)}
	return syscall.Sendto(fd, r.packet(lifetime), 0, dst)
}

func upstreamRA(rows []route) string {
	if len(rows) != 1 {
		return "需要唯一的上游 IPv6 默认路由"
	}
	g, err := netip.ParseAddr(rows[0].Gateway)
	if err != nil || !g.Is6() || !g.IsLinkLocalUnicast() {
		return "未检测到上游 IPv6 网关"
	}
	if rows[0].Pref == "high" {
		return "已有高优先级 IPv6 路由，暂停通告"
	}
	return ""
}

func routerCandidate(n Settings) (raRouter, string) {
	var r raRouter
	if !n.Enabled || !n.AutoIPv6 || !n.Gateway || !n.SmartDNS || !n.IPv6 || !n.DNS {
		return r, ""
	}
	iface, e := net.InterfaceByName(n.Interface)
	if e != nil || len(iface.HardwareAddr) != 6 || iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 {
		return r, "LAN 接口不可用"
	}
	addr, e := netip.ParseAddr(lanDNS6(n))
	if e != nil || readTrim("/proc/sys/net/ipv6/conf/"+iface.Name+"/forwarding") != "1" {
		return r, "需要 LAN 链路本地地址和 IPv6 转发"
	}
	rows, e := ipFamily("-6", "route", "show", "default", "dev", iface.Name, "table", "main")
	if e != nil {
		return r, "无法检查 IPv6 上游"
	}
	if reason := upstreamRA(rows); reason != "" {
		return r, reason
	}
	r.index = iface.Index
	r.ip = addr
	copy(r.mac[:], iface.HardwareAddr)
	return r, ""
}

type raPublisher struct {
	current raRouter
	last    time.Time
}

func (a *raPublisher) check(recoveryErr error) {
	var n Settings
	var bad bool
	_, err := locked(func(j *Journal) (any, error) {
		n = j.Network
		if n.AutoIPv6 {
			l, e := loadLease()
			bad = e != nil || active(j.Change.Status) || l.Degraded || !l.DNS || l.DNSFailed || !l.Rule6 || !l.Route6 || l.GatewayFailed >= 2 || l.Trusted.Failures >= 2 || !j.Proxy.Enabled
		}
		return nil, nil
	})
	if err != nil || recoveryErr != nil || bad {
		a.update(raRouter{}, "等待网关、代理和 DNS 就绪")
		return
	}
	r, reason := routerCandidate(n)
	if r.index != 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(r.ip.String()+"%"+n.Interface, "53"))
		}}
		ips, e := resolver.LookupIP(ctx, "ip4", "gateway560.home.arpa.")
		if e != nil || len(ips) == 0 || ips[0].String() != n.LAN || !listenerHealthy(n) {
			a.update(raRouter{}, "IPv6 DNS 或代理不可用")
			return
		}
	}
	a.update(r, reason)
}

func (a *raPublisher) update(r raRouter, reason string) {
	if a.current.index != 0 && a.current != r {
		if a.current.send(0) != nil {
			println("IPv6 通告撤回失败，等待有效期届满")
		}
		a.current = raRouter{}
	}
	if r.index != 0 {
		if a.current == r && time.Since(a.last) < 6*time.Second {
			return
		}
		if r.send(raSeconds) == nil {
			a.current = r
			a.last = time.Now()
			reason = "正在通告 · 高优先级 · " + r.ip.String()
		} else {
			reason = "发送失败，请检查接口与服务权限"
		}
	}
	if reason == "" {
		if exists(raPath) {
			_ = os.Remove(raPath)
		}
		return
	}
	_ = Atomic(raPath, []byte(reason))
}

func raStatus() string {
	if f, e := os.Stat(raPath); e == nil && time.Since(f.ModTime()) < raSeconds*time.Second {
		return readTrim(raPath)
	}
	return "等待通告"
}
