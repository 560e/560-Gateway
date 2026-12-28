package api

import (
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"gateway560/internal/core"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"time"
)

var rateLimit = errors.New("limit")

func validAccountPassword(password string) bool {
	if len(password) > 256 || strings.TrimSpace(password) != password {
		return false
	}
	chars := []rune(password)
	return len(chars) >= 8 && strings.Trim(password, string(chars[0])) != ""
}

func (s *Server) revoke(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.sessions {
		if v.User == name {
			delete(s.sessions, k)
		}
	}
}
func (s *Server) accounts(method, op, k string, u Session, i Input) (any, error) {
	select {
	case s.auth <- true:
		defer func() { <-s.auth }()
	default:
		return nil, rateLimit
	}
	if method == "GET" {
		switch op {
		case "auth/sessions":
			s.mu.Lock()
			defer s.mu.Unlock()
			list := []M{}
			for hash, v := range s.sessions {
				if v.Until > time.Now().Unix() {
					list = append(list, M{"id": hash[:24], "current": hash == k, "user": v.User, "source": v.Source, "until": v.Until})
				}
			}
			return list, nil
		case "users":
			rows, e := s.db.Query("SELECT name,role,name in (SELECT name FROM disabled) FROM users ORDER BY role,name")
			if e != nil {
				return nil, core.Offline
			}
			defer rows.Close()
			list := []M{}
			for rows.Next() {
				var n, r string
				var off bool
				if rows.Scan(&n, &r, &off) != nil {
					return nil, core.Offline
				}
				list = append(list, M{"name": n, "role": r, "disabled": off})
			}
			return list, nil
		}
	}
	if op == "auth/sessions" && method == "DELETE" {
		s.mu.Lock()
		defer s.mu.Unlock()
		for hash := range s.sessions {
			if hash[:24] == i.ID && hash != k {
				delete(s.sessions, hash)
				return true, nil
			}
		}
		return nil, missing
	}
	if op == "users/rename" && method == "PUT" {
		if u.Role != "admin" || !accountName.MatchString(i.Username) || !accountName.MatchString(i.Name) || i.Name == i.Username {
			return nil, core.Invalid
		}
		tx, err := s.db.Begin()
		if err != nil {
			return nil, core.Offline
		}
		defer tx.Rollback()
		var taken bool
		if tx.QueryRow("SELECT EXISTS(SELECT 1 FROM users WHERE name=? UNION ALL SELECT 1 FROM disabled WHERE name=?)", i.Name, i.Name).Scan(&taken) != nil {
			return nil, core.Offline
		}
		if taken {
			return nil, errors.New("用户名已被使用")
		}
		result, err := tx.Exec("UPDATE users SET name=? WHERE name=? AND (role='viewer' OR name=?)", i.Name, i.Username, u.User)
		if err != nil {
			return nil, core.Offline
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return nil, missing
		}
		if _, err := tx.Exec("UPDATE disabled SET name=? WHERE name=?", i.Name, i.Username); err != nil || tx.Commit() != nil {
			return nil, core.Offline
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for id, session := range s.sessions {
			if session.User != i.Username {
				continue
			}
			if id == k {
				session.User = i.Name
				s.sessions[id] = session
			} else {
				delete(s.sessions, id)
			}
		}
		return M{"self": i.Username == u.User}, nil
	}
	if op == "auth/password" && method == "PUT" {
		if !s.allow("password", 5) {
			return nil, rateLimit
		}
		var salt string
		var h []byte
		if s.db.QueryRow("SELECT salt,hash FROM users WHERE name=?", u.User).Scan(&salt, &h) != nil || subtle.ConstantTimeCompare(key(i.Current, salt), h) != 1 {
			return nil, errors.New("当前密码错误")
		}
		if i.Password == i.Current || !validAccountPassword(i.Password) {
			return nil, core.Invalid
		}
		salt = core.Token()
		if _, e := s.db.Exec("UPDATE users SET salt=?,hash=? WHERE name=?", salt, key(i.Password, salt), u.User); e != nil {
			return nil, core.Offline
		}
		s.revoke(u.User)
		return true, nil
	}
	if op == "users" && (method == "PUT" || method == "DELETE") {
		var role string
		if s.db.QueryRow("SELECT role FROM users WHERE name=?", i.Username).Scan(&role) != nil || role != "viewer" {
			return nil, core.Invalid
		}
		var e error
		if method == "DELETE" {
			if i.Confirm != "delete" {
				return nil, core.Invalid
			}
			_, e = s.db.Exec("DELETE FROM users WHERE name=? AND role='viewer'", i.Username)
			s.db.Exec("DELETE FROM disabled WHERE name=?", i.Username)
		} else if i.Disabled {
			_, e = s.db.Exec("INSERT OR IGNORE INTO disabled VALUES(?)", i.Username)
		} else {
			_, e = s.db.Exec("DELETE FROM disabled WHERE name=?", i.Username)
		}
		if e != nil {
			return nil, core.Offline
		}
		s.revoke(i.Username)
		return true, nil
	}
	return nil, missing
}
func (s *Server) events(w http.ResponseWriter, r *http.Request, key string) {
	select {
	case s.streams <- true:
		defer func() { <-s.streams }()
	default:
		http.Error(w, "limit", 429)
		return
	}
	f, ok := w.(http.Flusher)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	interval := 5 * time.Second
	if core.Lightweight() {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for n := 0; n < 10; n++ {
		s.mu.Lock()
		session, ok := s.sessions[key]
		s.mu.Unlock()
		if !ok || session.Until <= time.Now().Unix() {
			return
		}
		fmt.Fprintf(w, "event: metrics\ndata: %s\n\n", core.JSON(status()))
		f.Flush()
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *Server) job(fn func() (any, error)) (any, error) {
	select {
	case s.workers <- true:
	default:
		return nil, rateLimit
	}
	id := core.Token()
	if _, e := s.db.Exec("INSERT INTO jobs VALUES(?,unixepoch(),'running','')", id); e != nil {
		<-s.workers
		return nil, core.Offline
	}
	go func() {
		defer func() { <-s.workers }()
		data, e := fn()
		state := "done"
		result := string(core.JSON(data))
		if e != nil {
			state = "failed"
			result = string(core.JSON(e.Error()))
		}
		if len(result) > 16384 {
			result = "null"
		}
		s.db.Exec("UPDATE jobs SET state=?, result=? WHERE id=?", state, result, id)
		s.db.Exec("DELETE FROM jobs WHERE state!='running' AND rowid<=(SELECT max(rowid)-100 FROM jobs)")
	}()
	return M{"job": id}, nil
}
func (s *Server) jobInfo(id string) (any, error) {
	var ts int64
	var state, raw string
	if s.db.QueryRow("SELECT ts,state,result FROM jobs WHERE id=?", id).Scan(&ts, &state, &raw) != nil {
		return nil, missing
	}
	var data any
	json.Unmarshal([]byte(raw), &data)
	return M{"id": id, "state": state, "time": ts, "result": data}, nil
}

type Access struct{ Address, CIDR, Cert, PrivateKey string }

// A workstation may reach the same listener over its LAN or its Mesh address.
func accessPrefixes(value string, listener netip.Addr) ([]netip.Prefix, error) {
	parts := strings.Split(value, ",")
	if len(parts) > 16 {
		return nil, core.Invalid
	}
	var prefixes []netip.Prefix
	for _, part := range parts {
		p, err := netip.ParsePrefix(strings.TrimSpace(part))
		if err != nil || p != p.Masked() || p.Bits() == 0 || p.Addr().Is4() != listener.Is4() || p.Addr().Is4In6() {
			return nil, core.Invalid
		}
		if !localManagementIP(p.Addr()) {
			return nil, core.Invalid
		}
		prefixes = append(prefixes, p)
	}
	return prefixes, nil
}

func localManagementIP(ip netip.Addr) bool {
	return ip.IsPrivate() || ip.IsLoopback() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}
func sourceAllowed(ip netip.Addr, prefixes []netip.Prefix) bool {
	if !localManagementIP(ip) {
		return false
	}
	for _, p := range prefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// Remote administrators may add one host without changing the TLS listener,
// broadening a subnet, or removing the current recovery path.
func (s *Server) addManagementHost(a Access) (any, error) {
	s.accessMu.Lock()
	defer s.accessMu.Unlock()
	if s.https == nil || s.extra.Address != a.Address || read(s.dir+"/ip-next.json") != "" {
		return nil, core.Conflict
	}
	addr, err := netip.ParseAddrPort(a.Address)
	if err != nil {
		return nil, core.Invalid
	}
	source := strings.TrimSpace(a.CIDR)
	if ip, e := netip.ParseAddr(source); e == nil && ip.Zone() == "" {
		source = netip.PrefixFrom(ip, ip.BitLen()).String()
	}
	next, err := accessPrefixes(source, addr.Addr())
	if err != nil || len(next) != 1 || !next[0].IsSingleIP() || next[0].Addr().IsLoopback() {
		return nil, errors.New("请填写单个内网或组网 IP 地址")
	}
	current, err := accessPrefixes(s.extra.CIDR, addr.Addr())
	if err != nil {
		return nil, err
	}
	if sourceAllowed(next[0].Addr(), current) {
		return true, nil
	}
	if len(current) >= 16 {
		return nil, errors.New("允许来源已达 16 个，请从回环入口整理")
	}
	updated := s.extra
	updated.CIDR += "," + next[0].String()
	if core.Atomic(s.dir+"/access.json", core.JSON(updated)) != nil {
		return nil, core.Offline
	}
	s.extra = updated
	return true, nil
}

// Read under the same lock as edits so a delayed retry cannot undo a DELETE
// or replace a listener activated during an address change.
func (s *Server) restoreAccess() error {
	s.accessMu.Lock()
	defer s.accessMu.Unlock()
	if s.https != nil {
		return nil
	}
	b, err := os.ReadFile(s.dir + "/access.json")
	if os.IsNotExist(err) {
		return nil
	}
	var a Access
	if err != nil || json.Unmarshal(b, &a) != nil {
		return core.Invalid
	}
	_, err = s.openAccessLocked(a, false)
	return err
}

func (s *Server) access(method string, a Access) (any, error) {
	s.accessMu.Lock()
	defer s.accessMu.Unlock()
	path := s.dir + "/access.json"
	if method == "GET" {
		return M{"Address": s.extra.Address, "CIDR": s.extra.CIDR, "active": s.https != nil, "configured": read(path) != ""}, nil
	}
	if read(s.dir+"/ip-next.json") != "" && s.https != nil {
		return nil, core.Conflict
	}
	if method == "DELETE" {
		if s.https != nil {
			s.https.Close()
			s.https = nil
		}
		s.extra = Access{}
		if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
			return nil, core.Offline
		}
		return true, nil
	}
	if method != "PUT" {
		return nil, missing
	}
	return s.openAccessLocked(a, true)
}

func (s *Server) openAccessLocked(a Access, persist bool) (any, error) {
	if a.Cert == "" && a.PrivateKey == "" {
		a.Cert = s.extra.Cert
		a.PrivateKey = s.extra.PrivateKey
	}
	addr, e := netip.ParseAddrPort(a.Address)
	prefixes, pe := accessPrefixes(a.CIDR, addr.Addr())
	if e != nil || pe != nil || !localManagementIP(addr.Addr()) || addr.Port() < 1024 || len(a.Cert)+len(a.PrivateKey) > 64000 {
		return nil, core.Invalid
	}
	pair, e := tls.X509KeyPair([]byte(a.Cert), []byte(a.PrivateKey))
	if e != nil || pair.Leaf == nil || pair.Leaf.VerifyHostname(addr.Addr().String()) != nil || time.Now().After(pair.Leaf.NotAfter) || time.Now().Before(pair.Leaf.NotBefore) {
		return nil, errors.New("证书、有效期、IP SAN 或私钥不匹配")
	}
	if s.https != nil && s.extra.Address == a.Address {
		return nil, errors.New("请通过回环入口先关闭原 HTTPS 监听再修改")
	}
	srv, e := s.serveAccess(a, pair, prefixes)
	if e != nil {
		return nil, e
	}
	if persist && core.Atomic(s.dir+"/access.json", core.JSON(a)) != nil {
		srv.Close()
		return nil, core.Offline
	}
	old := s.https
	s.extra = a
	s.https = srv
	if old != nil {
		old.Close()
	}
	return M{"Address": a.Address}, nil
}

// ValidLegacyBackup keeps the alpha.1 checksum stable as Settings gains new fields.
func ValidLegacyBackup(b Backup, checksum string) bool {
	h, e := os.Hostname()
	s := b.Settings
	if e != nil || b.Host != h || b.Version != 1 || s.Kind != "proxy" || s.YAML != "" || s.Password != "" {
		return false
	}
	old := struct {
		Kind                                   string
		Routes                                 []string
		Exit, AcceptDNS, AcceptRoutes, Enabled bool
		YAML, Mode, LAN, Password              string
		Port                                   int
		Devices                                []string
		Interface, CIDR, Failure, Upstream     string
		IPv4, DNS, NAT                         bool
	}{s.Kind, s.Routes, s.Exit, s.AcceptDNS, s.AcceptRoutes, s.Enabled, s.YAML, s.Mode, s.LAN, s.Password, s.Port, s.Devices, s.Interface, s.CIDR, s.Failure, s.Upstream, s.IPv4, s.DNS, s.NAT}
	var stripped core.Settings
	if json.Unmarshal(core.JSON(old), &stripped) != nil {
		return false
	}
	withPorts := stripped
	withPorts.ControllerPort, withPorts.TProxyPort, withPorts.DNSPort, withPorts.ProxyDNS = s.ControllerPort, s.TProxyPort, s.DNSPort, s.ProxyDNS
	if string(core.JSON(withPorts)) != string(core.JSON(s)) {
		return false
	}
	snapshot := struct {
		Version  int
		Host     string
		Settings any
	}{1, h, old}
	return checksum == core.Hash(core.JSON(b)) || (string(core.JSON(stripped)) == string(core.JSON(s)) && checksum == core.Hash(core.JSON(snapshot)))
}

func (s *Server) serveAccess(a Access, pair tls.Certificate, prefixes []netip.Prefix) (*http.Server, error) {
	alias := accessAlias(a)
	ln, e := net.Listen("tcp", a.Address)
	if e != nil {
		return nil, core.Conflict
	}
	srv := &http.Server{ConnContext: markConnection, ReadTimeout: 15 * time.Second, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16384, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		src, err := netip.ParseAddrPort(r.RemoteAddr)
		allowed := prefixes
		s.accessMu.Lock()
		if s.extra.Address == a.Address && s.extra.CIDR != a.CIDR {
			allowed, _ = accessPrefixes(s.extra.CIDR, src.Addr())
		}
		s.accessMu.Unlock()
		if err != nil || r.Host != a.Address && (alias == "" || !strings.EqualFold(r.Host, alias)) {
			http.Error(w, "Forbidden", 403)
			return
		}
		if !sourceAllowed(src.Addr(), allowed) {
			http.Error(w, "当前来源 "+src.Addr().String()+" 未获授权。请从已允许的设备进入「系统设置 → 管理入口与 HTTPS」添加此地址。", 403)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			if r.Host != a.Address {
				if r.Header.Get("Origin") == "https://"+r.Host {
					r.Header.Set("Origin", "https://"+a.Address)
				} else if r.Method != "GET" {
					http.Error(w, "Forbidden", 403)
					return
				}
				r.Host = a.Address
			}
			s.ServeHTTP(w, r)
		} else {
			s.assets.ServeHTTP(w, r)
		}
	})}
	go srv.Serve(tls.NewListener(ln, &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}))
	return srv, nil
}
