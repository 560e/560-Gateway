package api

import (
	"crypto/tls"
	"encoding/json"
	"gateway560/internal/core"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"time"
)

// UDP connect performs route selection without sending a packet. Never bind
// management to a tunnel, container bridge, public IP or wildcard listener.
func primaryLAN() (netip.Prefix, error) {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return netip.Prefix{}, err
	}
	defer c.Close()
	ip := c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	links, err := net.Interfaces()
	if err != nil {
		return netip.Prefix{}, err
	}
	for _, link := range links {
		if link.Flags&net.FlagUp == 0 || !physicalLAN.MatchString(link.Name) {
			continue
		}
		addrs, _ := link.Addrs()
		for _, addr := range addrs {
			p, e := netip.ParsePrefix(addr.String())
			if e == nil && p.Addr() == ip && validLAN(p) {
				return p, nil
			}
		}
	}
	return netip.Prefix{}, core.Offline
}

var physicalLAN = regexp.MustCompile("^(eth[0-9]|en[a-z0-9]|wl[a-z0-9]|lan[0-9])")
var lanLabel = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")

func validLAN(p netip.Prefix) bool {
	return p.IsValid() && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() >= 8 && p.Bits() <= 30 && p.Masked().Addr().IsPrivate() && p.Masked().Addr() != p.Addr() && (p.Addr().As4()[0] == 10 || p.Addr().As4()[0] == 172 && p.Bits() >= 12 || p.Addr().As4()[0] == 192 && p.Bits() >= 16)
}

func (s *Server) watchLAN() {
	name := read("/etc/560-gateway/lan-name")
	if !lanLabel.MatchString(name) {
		return
	}
	for delay := time.Second; ; delay = min(delay*2, 15*time.Second) {
		if p, e := primaryLAN(); e == nil {
			s.syncLAN(name+".local", p)
		}
		time.Sleep(delay)
	}
}
func (s *Server) syncLAN(name string, p netip.Prefix) {
	s.accessMu.Lock()
	defer s.accessMu.Unlock()
	if !validLAN(p) || read(s.dir+"/ip-next.json") != "" {
		return
	}
	ip := p.Addr().String()
	addr := net.JoinHostPort(ip, "56080")
	if s.extra.Address == addr {
		return
	}
	a := s.extra
	if a.Address == "" {
		if raw := read(s.dir + "/access.json"); raw != "" {
			if json.Unmarshal([]byte(raw), &a) != nil {
				return
			}
			if a.Address != addr {
				var err error
				a, err = moveLAN(a, name, p)
				if err != nil {
					return
				}
			}
			if accessAlias(a) != name+":56080" {
				return
			}
			_, _ = s.openAccessLocked(a, true)
			return
		}
		if s.ready() {
			return
		}
		a = Access{Address: addr, CIDR: p.Masked().String()}
		next, err := issueAccess(a, ip, []string{name}, time.Now().AddDate(2, 0, 0))
		if err == nil {
			_, _ = s.openAccessLocked(next, true)
		}
		return
	}
	next, e := moveLAN(a, name, p)
	if e == nil {
		_, _ = s.openAccessLocked(next, true)
	}
}

func accessAlias(a Access) string {
	pair, e := tls.X509KeyPair([]byte(a.Cert), []byte(a.PrivateKey))
	if e != nil || pair.Leaf == nil || len(pair.Leaf.DNSNames) != 1 {
		return ""
	}
	host := pair.Leaf.DNSNames[0]
	if !strings.HasSuffix(host, ".local") || !lanLabel.MatchString(strings.TrimSuffix(host, ".local")) {
		return ""
	}
	_, port, _ := net.SplitHostPort(a.Address)
	return net.JoinHostPort(host, port)
}
func moveLAN(a Access, name string, p netip.Prefix) (Access, error) {
	if !validLAN(p) || accessAlias(a) != name+":56080" || strings.Split(a.CIDR, ",")[0] != p.Masked().String() {
		return a, core.Invalid
	}
	return newAccess(a, p.Addr().String())
}
