package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"gateway560/internal/core"
	"math/big"
	"net"
	"net/netip"
	"os"
	"time"
)

type ipNext struct {
	ID, IP string
	Access Access
}

func newAccess(a Access, ip string) (Access, error) {
	_, port, e := net.SplitHostPort(a.Address)
	if e != nil {
		return a, e
	}
	a.Address = net.JoinHostPort(ip, port)
	pair, e := tls.X509KeyPair([]byte(a.Cert), []byte(a.PrivateKey))
	if e != nil || pair.Leaf == nil {
		return a, core.Invalid
	}
	cert := pair.Leaf
	if cert.VerifyHostname(ip) == nil {
		return a, nil
	}
	if cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature) != nil {
		return a, errors.New("请先配置包含新 IP 的 HTTPS 证书")
	}
	return issueAccess(a, ip, cert.DNSNames, cert.NotAfter)
}

func issueAccess(a Access, ip string, names []string, expires time.Time) (Access, error) {
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return a, e
	}
	serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if e != nil {
		return a, e
	}
	t := &x509.Certificate{SerialNumber: serial, DNSNames: names, IPAddresses: []net.IP{net.ParseIP(ip)}, NotBefore: time.Now().Add(-time.Minute), NotAfter: expires, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if e != nil {
		return a, e
	}
	raw, e := x509.MarshalECPrivateKey(key)
	if e != nil {
		return a, e
	}
	a.Cert = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	a.PrivateKey = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: raw}))
	return a, nil
}

func (s *Server) changeIP(q core.Request, host string) (any, error) {
	if q.Op == "rollback" {
		return core.Call(q)
	}
	s.accessMu.Lock()
	defer s.accessMu.Unlock()
	path := s.dir + "/ip-next.json"
	if q.Op == "confirm" {
		var next ipNext
		if raw := read(path); raw != "" {
			if json.Unmarshal([]byte(raw), &next) != nil || next.ID != q.ID || next.Access.Address != host || s.trial == nil {
				return nil, errors.New("请从新 HTTPS 地址登录确认")
			}
		}
		return core.Call(q)
	}
	if read(path) != "" {
		return nil, core.Conflict
	}
	result, e := core.Call(q)
	if e != nil {
		return nil, e
	}
	m, _ := result.(map[string]any)
	var data struct {
		Before, After struct{ Settings core.Settings }
	}
	if json.Unmarshal(core.JSON(m), &data) != nil {
		return nil, core.Invalid
	}
	old, n := data.Before.Settings, data.After.Settings
	if n.Kind != "address" || n.LAN == old.LAN {
		return result, nil
	}
	current, _, _ := net.SplitHostPort(s.extra.Address)
	if current != old.LAN && !(current == "" && read(s.dir+"/access.json") != "") {
		return result, nil
	}
	a, e := newAccess(s.extra, n.LAN)
	if e == nil {
		e = core.Atomic(path, core.JSON(ipNext{q.ID, n.LAN, a}))
	}
	if e == nil {
		e = s.startTrial(a)
	}
	if e != nil {
		q.Op = "rollback"
		_, _ = core.Call(q)
		return nil, errors.New("无法迁移 HTTPS，请检查证书是否支持新 IP 及端口占用")
	}
	return result, nil
}
func (s *Server) startTrial(a Access) error {
	ap, e := netip.ParseAddrPort(a.Address)
	if e != nil {
		return e
	}
	prefixes, e := accessPrefixes(a.CIDR, ap.Addr())
	if e != nil {
		return e
	}
	pair, e := tls.X509KeyPair([]byte(a.Cert), []byte(a.PrivateKey))
	if e != nil {
		return e
	}
	if pair.Leaf == nil || pair.Leaf.VerifyHostname(ap.Addr().String()) != nil || time.Now().After(pair.Leaf.NotAfter) {
		return core.Invalid
	}
	s.trial, e = s.serveAccess(a, pair, prefixes)
	return e
}

// A persisted handoff lets the web process recover independently of the agent.
func (s *Server) watchIP() {
	path := s.dir + "/ip-next.json"
	for {
		if read(path) != "" {
			s.syncIP(path)
		}
		time.Sleep(time.Second)
	}
}
func (s *Server) syncIP(path string) {
	s.accessMu.Lock()
	defer s.accessMu.Unlock()
	var n ipNext
	if json.Unmarshal([]byte(read(path)), &n) != nil {
		return
	}
	v, e := core.Call(core.Request{Op: "address/state"})
	if e != nil {
		return
	}
	state, ok := v.(map[string]any)
	if !ok {
		return
	}
	if state["id"] == n.ID && state["status"] == "awaiting_confirm" {
		if s.trial == nil {
			_ = s.startTrial(n.Access)
		}
		return
	}
	if state["fixed"] == n.IP {
		if s.extra.Address != n.Access.Address {
			if s.trial == nil && s.startTrial(n.Access) != nil {
				return
			}
			if core.Atomic(s.dir+"/access.json", core.JSON(n.Access)) != nil {
				return
			}
			old := s.https
			s.extra = n.Access
			s.https = s.trial
			s.trial = nil
			if old != nil {
				go old.Close()
			}
		}
	} else if s.trial != nil {
		go s.trial.Close()
		s.trial = nil
	}
	os.Remove(path)
}
