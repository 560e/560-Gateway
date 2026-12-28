package api

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"gateway560/internal/core"
	"golang.org/x/crypto/argon2"
	"io"
	_ "modernc.org/sqlite"
	"net"
	"net/http"
	"net/netip"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type M = core.Map
type Session struct {
	User, Role, CSRF, Source string
	Until                    int64
}
type openedKey struct{}

func markConnection(ctx context.Context, _ net.Conn) context.Context {
	return context.WithValue(ctx, openedKey{}, time.Now().UnixNano())
}

type Input struct {
	localHost   string
	Site        Site
	Profile     MeshProfile
	UseSavedKey bool
	core.Request
	Scope                                          string
	PlainHTTP                                      bool
	Current                                        string
	Access                                         Access
	Interval, Offset                               int
	Disabled, Encrypted, Async                     bool
	Daily                                          bool
	Username, Password, Token, Name, URL, Checksum string
	Backup                                         Backup
}
type Server struct {
	trial                         *http.Server
	releaseMu                     sync.Mutex
	resolvers                     resolverCache
	db                            *sql.DB
	dir, host                     string
	mu, subMu, profileMu          sync.Mutex
	sessions                      map[string]Session
	hits                          map[string][]time.Time
	auth, fetch, streams, workers chan bool
	accessMu, downloadMu, probeMu sync.Mutex
	extra                         Access
	https                         *http.Server
	assets                        http.Handler
}
type Backup struct {
	Version  int
	Host     string
	Settings core.Settings
}

func New(dir, host string) (*Server, error) {
	db, e := sql.Open("sqlite", dir+"/gateway.db")
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=3000;
 CREATE TABLE IF NOT EXISTS mesh_profile(id INTEGER PRIMARY KEY CHECK(id=1),data BLOB NOT NULL,secret BLOB);
 CREATE TABLE IF NOT EXISTS component_policy(name TEXT PRIMARY KEY, auto INTEGER NOT NULL DEFAULT 0, tag TEXT NOT NULL DEFAULT '',checked INTEGER NOT NULL DEFAULT 0, attempted TEXT NOT NULL DEFAULT '',result TEXT NOT NULL DEFAULT '');
 INSERT OR IGNORE INTO component_policy(name) VALUES('tailscale'),('mihomo');
 CREATE TABLE IF NOT EXISTS site(id INTEGER PRIMARY KEY CHECK(id=1),version INTEGER NOT NULL,data TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS grants(id TEXT PRIMARY KEY,scope TEXT,plain INTEGER);
 CREATE TABLE IF NOT EXISTS subresult(id TEXT PRIMARY KEY,ts INTEGER,result TEXT);
 CREATE TABLE IF NOT EXISTS jobs(id TEXT PRIMARY KEY,ts INTEGER,state TEXT,result TEXT);
 UPDATE jobs SET state='failed',result='"任务被服务重启中断"' WHERE state='running';
 CREATE TABLE IF NOT EXISTS disabled(name TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS suboptions(id TEXT PRIMARY KEY, hours INTEGER, disabled INTEGER);
 CREATE TABLE IF NOT EXISTS users(name TEXT PRIMARY KEY,salt TEXT,hash BLOB,role TEXT);
 CREATE TABLE IF NOT EXISTS audit(id INTEGER PRIMARY KEY,ts INTEGER,actor TEXT,action TEXT,result INTEGER);
 CREATE TABLE IF NOT EXISTS schedule(id TEXT PRIMARY KEY,due INTEGER,failures INTEGER);
 CREATE TABLE IF NOT EXISTS subs(id TEXT PRIMARY KEY,name TEXT,updated INTEGER);
 `)
	if e != nil {
		return nil, e
	}
	s := &Server{db: db, host: host, dir: dir, sessions: map[string]Session{}, hits: map[string][]time.Time{}, auth: make(chan bool, 1), fetch: make(chan bool, 2), streams: make(chan bool, 6), workers: make(chan bool, 3)}
	if !s.ready() {
		if e = core.Atomic(dir+"/setup.token", []byte(core.Token()+"\n")); e != nil {
			return nil, e
		}
	}
	return s, nil
}
func (s *Server) ready() bool {
	var n int
	return s.db.QueryRow("SELECT count(*) FROM users").Scan(&n) == nil && n > 0
}
func (s *Server) allow(k string, max int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	a := s.hits[k]
	for len(a) > 0 && now.Sub(a[0]) > time.Minute {
		a = a[1:]
	}
	if len(a) >= max {
		return false
	}
	s.hits[k] = append(a, now)
	return true
}

var accountName = regexp.MustCompile("^[a-zA-Z0-9_.-]{2,32}$")

func key(p, s string) []byte { return argon2.IDKey([]byte(p), []byte(s), 3, 32*1024, 1, 32) }
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request, op string, i Input) (any, int) {
	select {
	case s.auth <- true:
		defer func() { <-s.auth }()
	default:
		return nil, 429
	}
	if !s.allow("auth", 10) {
		return nil, 429
	}
	if len(i.Password) > 256 || !accountName.MatchString(i.Username) {
		return nil, 400
	}
	role := "admin"
	if op == "auth/login" && i.Username == "admin" && i.Password == "admin" && !s.ready() {
		// Never create a session for public factory credentials.
		return M{"mustChange": true}, 200
	}
	if op != "auth/login" {
		if !validAccountPassword(i.Password) {
			return nil, 400
		}
		if op == "setup/initialize" {
			path := s.dir + "/setup.token"
			info, e := os.Stat(path)
			if e != nil || s.ready() || time.Since(info.ModTime()) > 15*time.Minute || i.Token == "" || subtle.ConstantTimeCompare([]byte(read(path)), []byte(i.Token)) != 1 {
				return nil, 403
			}
		} else {
			role = "viewer"
		}
		salt := core.Token()
		if _, e := s.db.Exec("INSERT INTO users VALUES(?,?,?,?)", i.Username, salt, key(i.Password, salt), role); e != nil {
			return nil, 409
		}
		if role == "viewer" {
			return true, 200
		}
		os.Remove(s.dir + "/setup.token")
	} else {
		var salt string
		var h []byte
		e := s.db.QueryRow("SELECT salt,hash,role FROM users WHERE name=? AND name NOT IN (SELECT name FROM disabled)", i.Username).Scan(&salt, &h, &role)
		if subtle.ConstantTimeCompare(key(i.Password, salt), h) != 1 || e != nil {
			return nil, 401
		}
	}
	sid := core.Token()
	source, _, _ := net.SplitHostPort(r.RemoteAddr)
	sess := Session{i.Username, role, core.Token(), source, time.Now().Add(8 * time.Hour).Unix()}
	s.mu.Lock()
	for k, v := range s.sessions {
		if v.Until <= time.Now().Unix() {
			delete(s.sessions, k)
		}
	}
	s.sessions[core.Hash([]byte(sid))] = sess
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: "gw560", Value: sid, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: 28800})
	return sess, 200
}
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	id := core.Token()[:16]
	op := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	actor := "anonymous"
	write := r.Method != "GET"
	probe := false
	reply := func(data any, code int) {
		out := M{"ok": code == 200, "request_id": id}
		if code == 200 {
			out["data"] = data
		} else {
			msg := map[int]string{400: "输入无效，请检查账号和密码长度", 401: "请登录或检查凭据", 403: "权限不足或初始化令牌无效", 404: "找不到此操作", 409: "版本或配置冲突", 422: "配置不受支持", 429: "操作过于频繁，请稍后重试", 503: "服务不可用，请检查 Agent 或组件"}[code]
			if e, ok := data.(error); ok {
				msg = e.Error()
			}
			out["error"] = M{"code": http.StatusText(code), "message": msg, "retryable": code >= 500}
		}
		// Sample successful dashboard probes without suppressing authentication failures.
		if write && (!probe || code != 200 || !core.Lightweight() && s.allow("probe-audit", 1)) && s.allow("audit", 120) {
			action := "request"
			if strings.HasPrefix(op, "setup/") {
				action = "setup"
			} else if p, _, _ := strings.Cut(op, "/"); strings.Contains(" auth mesh proxy network changes subscriptions restore backups diagnostics users components system ", " "+p+" ") {
				action = p
				if !strings.Contains(strings.TrimPrefix(op, p+"/"), "/") && regexp.MustCompile("^[a-z]+/(login|logout|connect|disconnect|plan|settings|initialize|diagnostics|export|password|rename|sessions|access|safe-mode|batch|site|profile)$").MatchString(op) {
					action = op
				}
			}
			s.db.Exec("INSERT INTO audit(ts,actor,action,result) VALUES(unixepoch(),?,?,?)", actor, action, code)
			s.db.Exec("DELETE FROM audit WHERE id <= (SELECT max(id)-1000 FROM audit)")
		}
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(out)
	}
	if r.Host != s.host && r.TLS == nil {
		reply(nil, 403)
		return
	}
	var i Input
	if write {
		scheme := "http://"
		if r.TLS != nil {
			scheme = "https://"
		}
		if r.Header.Get("Origin") != scheme+r.Host || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			reply(nil, 403)
			return
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		d.DisallowUnknownFields()
		if d.Decode(&i) != nil || d.Decode(&struct{}{}) != io.EOF {
			reply(nil, 400)
			return
		}
	}
	if op == "setup/status" && !write {
		v, err := s.site()
		if err != nil {
			reply(err, 503)
			return
		}
		reply(M{"initialized": s.ready(), "site": v, "defaults": defaultSite}, 200)
		return
	}
	if (op == "setup/initialize" || op == "auth/login") && r.Method == "POST" {
		reply(s.authenticate(w, r, op, i))
		return
	}
	cookie, e := r.Cookie("gw560")
	if e != nil {
		reply(nil, 401)
		return
	}
	k := core.Hash([]byte(cookie.Value))
	s.mu.Lock()
	u, ok := s.sessions[k]
	s.mu.Unlock()
	if !ok || u.Until <= time.Now().Unix() {
		reply(nil, 401)
		return
	}
	i.localHost = r.Host
	i.ConnectedAt, _ = r.Context().Value(openedKey{}).(int64)
	if strings.HasPrefix(op, "changes/") && strings.HasSuffix(op, "/confirm") && i.ConnectedAt <= 0 {
		reply(nil, 403)
		return
	}
	actor = u.User
	if write && (r.Header.Get("X-CSRF-Token") != u.CSRF || u.Role != "admin" && op != "auth/logout") {
		reply(nil, 403)
		return
	}
	probe = r.Method == "POST" && op == "proxy/batch" && !i.Async
	if write && !probe && !s.allow("writes", 60) {
		reply(nil, 429)
		return
	}
	if op == "auth/logout" && r.Method == "POST" {
		s.mu.Lock()
		delete(s.sessions, k)
		s.mu.Unlock()
		reply(true, 200)
		return
	}
	if op == "users" && r.Method == "POST" {
		reply(s.authenticate(w, r, op, i))
		return
	}
	if op == "auth/me" && !write {
		reply(u, 200)
		return
	}
	if op == "events" && !write {
		s.events(w, r, k)
		return
	}
	if u.Role != "admin" && (op == "mesh/profile" || op == "logs" || op == "users" || op == "auth/sessions" || strings.HasPrefix(op, "jobs/") || op == "system/access" || op == "logs/services") {
		reply(nil, 403)
		return
	}
	var data any
	if !write {
		i.Offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
		if i.Offset < 0 || i.Offset > 1000 {
			i.Offset = 0
		}
		i.Name = r.URL.Query().Get("action")
	}
	switch op {
	case "auth/sessions", "auth/password", "users", "users/rename":
		data, e = s.accounts(r.Method, op, k, u, i)
	case "mesh/profile":
		data, e = s.meshProfile(r.Method, i)
	case "system/site":
		switch r.Method {
		case http.MethodGet:
			data, e = s.site()
		case http.MethodPut:
			data, e = s.saveSite(i.Site)
		default:
			reply(nil, 404)
			return
		}
	case "system/access":
		if write && r.TLS != nil {
			if r.Method != "PUT" || i.Access.Address != r.Host || i.Access.Cert != "" || i.Access.PrivateKey != "" {
				reply(nil, 403)
				return
			}
			data, e = s.addManagementHost(i.Access)
		} else {
			data, e = s.access(r.Method, i.Access)
		}
	default:
		data, e = s.route(r.Method, op, i)
	}
	if e != nil && e.Error() == "请重新建立管理连接" {
		w.Header().Set("Connection", "close")
		reply(e, 428)
		return
	}
	if e == nil {
		if strings.HasSuffix(op, "/apply") {
			w.Header().Set("Connection", "close")
		}
		reply(data, 200)
		return
	}
	code := 422
	switch e.Error() {
	case core.Offline.Error():
		code = 503
	case core.Conflict.Error():
		code = 409
	case "missing":
		reply(nil, 404)
		return
	case "limit":
		reply(nil, 429)
		return
	}
	reply(e, code)
}

var missing = errors.New("missing")

func (s *Server) route(method, op string, i Input) (any, error) {
	q := i.Request
	q.Op = op
	if method == "POST" && op == "mesh/connect" && i.UseSavedKey {
		if q.Key != "" || q.Confirm != op {
			return nil, core.Invalid
		}
		key, err := s.savedMeshKey(q.Server, i.Profile.Revision)
		if err != nil {
			return nil, err
		}
		q.Key = key
	}
	a := strings.Split(op, "/")
	if method == "POST" && op == "components/check" {
		if !s.allow("versions", 2) {
			return nil, rateLimit
		}
		return s.job(s.checkReleases)
	}
	if method == "POST" && len(a) == 3 && a[0] == "components" && a[2] == "auto" {
		if (a[1] != "tailscale" && a[1] != "mihomo") || q.Confirm != op || (i.Name != "on" && i.Name != "off") {
			return nil, core.Invalid
		}
		_, err := s.db.Exec("UPDATE component_policy SET auto=?,result='' WHERE name=?", i.Name == "on", a[1])
		return true, err
	}
	if method == "GET" && op == "components" {
		v, err := core.Call(q)
		if err != nil {
			return nil, err
		}
		components, ok := v.(map[string]any)
		if !ok {
			return nil, core.Offline
		}
		policy, err := s.componentPolicies()
		annotatePolicies(policy, components)
		components["updates"] = policy
		return components, err
	}
	if method == "GET" && len(a) == 2 && a[0] == "jobs" {
		return s.jobInfo(a[1])
	}
	if method == "POST" && len(a) == 3 && a[0] == "components" && (a[2] == "update" || a[2] == "restart") {
		q.Op = "component/" + a[2]
		q.ID = a[1]
		if q.Confirm != op {
			return nil, core.Invalid
		}
		if a[2] == "update" {
			if i.Name == "" || (q.ID != "mihomo" && q.ID != "tailscale") {
				return nil, core.Invalid
			}
			q.Digest = i.Name
			return s.job(func() (any, error) {
				raw, err := core.Call(core.Request{Op: "components"})
				if err != nil {
					return nil, err
				}
				v, _ := raw.(map[string]any)
				var tag string
				if s.db.QueryRow("SELECT tag FROM component_policy WHERE name=?", q.ID).Scan(&tag) != nil || tag != i.Name || !eligible(q.ID, v, tag) {
					return nil, core.Conflict
				}
				result, err := core.Call(q)
				if err != nil {
					return nil, err
				}
				after, _ := result.(map[string]any)
				if compareRelease(fmt.Sprint(after[q.ID]), i.Name) != "已是当前稳定版" {
					return nil, errors.New("安装后版本与目标不一致，请核对服务状态")
				}
				s.db.Exec("UPDATE component_policy SET result='' WHERE name=?", q.ID)
				return true, nil
			})
		}
		return s.job(func() (any, error) { return core.Call(q) })
	}
	if method == "POST" && op == "proxy/download" {
		if !s.allow("download-test", 4) || !s.downloadMu.TryLock() {
			return nil, rateLimit
		}
		defer s.downloadMu.Unlock()
		return core.Call(core.Request{Op: op})
	}
	if method == "POST" && op == "proxy/batch" && !i.Async {
		// Live measurements need neither a persisted job nor a polling request.
		names := q.Settings.Devices
		if len(names) == 0 || len(names) > 20 {
			return nil, core.Invalid
		}
		if !s.allow("probe", 60) || !s.probeMu.TryLock() {
			return nil, rateLimit
		}
		defer s.probeMu.Unlock()
		return core.Call(core.Request{Op: op, Settings: core.Settings{Devices: names, ProbeQUIC: q.Settings.ProbeQUIC}})
	}
	if method == "POST" && i.Async && (op == "mesh/diagnostics" || op == "proxy/batch") {
		return s.job(func() (any, error) { return core.Call(q) })
	}
	if method == "GET" && op == "logs/services" {
		return core.Call(q)
	}
	if method == "POST" && op == "system/safe-mode" && q.Confirm == "safe-mode" {
		return core.Call(q)
	}
	switch method + " " + op {
	case "GET system/status":
		return status(), nil
	case "GET system/resolvers", "POST system/resolvers":
		return s.resolvers.check(method == "POST"), nil
	case "GET system/hardware":
		return core.Call(q)
	case "GET system/address":
		return core.Call(q)
	case "GET system/interfaces":
		return network(), nil
	case "GET logs":
		rows, e := s.db.Query("SELECT ts,actor,action,result FROM audit WHERE (?='' OR instr(action,?)>0) ORDER BY id DESC LIMIT 50 OFFSET ?", i.Name, i.Name, i.Offset)
		if e != nil {
			return nil, core.Offline
		}
		defer rows.Close()
		out := []M{}
		for rows.Next() {
			var ts, result int
			var user, action string
			rows.Scan(&ts, &user, &action, &result)
			out = append(out, M{"time": ts, "user": user, "action": action, "result": result})
		}
		return out, nil
	case "POST diagnostics/export":
		m := status()
		delete(m, "host")
		delete(m, "interfaces")
		var auditFailures int
		if s.db.QueryRow("SELECT count(*) FROM audit WHERE result>=400 AND ts>=unixepoch()-86400").Scan(&auditFailures) == nil {
			m["failedRequests24h"] = auditFailures
		}
		if events, e := core.Call(core.Request{Op: "logs/services"}); e == nil {
			m["events"] = events
		}
		if check, e := core.Call(core.Request{Op: "system/preflight"}); e == nil {
			m["preflight"] = check
		}
		if current, e := core.Call(core.Request{Op: "status"}); e == nil {
			if state, ok := current.(map[string]any); ok {
				m["runtime"] = state["runtime"]
				m["transaction"] = state["status"]
			}
		}
		if info, e := core.Call(core.Request{Op: "components"}); e == nil {
			m["components"] = info
		}
		return m, nil
	case "GET network/policies", "GET network/dns", "GET changes/current":
		q.Op = "status"
	case "GET system/preflight", "GET mesh/status", "GET mesh/peers", "GET proxy/status", "GET proxy/groups", "GET proxy/traffic", "POST mesh/connect", "POST mesh/disconnect", "POST mesh/logout", "POST mesh/diagnostics":
	case "POST backups":
		q.Op = "backup"
		q.Subs = nil
		if i.Encrypted {
			if len([]rune(q.Passphrase)) < 12 {
				return nil, errors.New("请使用至少 12 字符的独立口令")
			}
			rows, e := s.db.Query("SELECT s.id,s.name,coalesce(o.hours,24),coalesce(o.disabled,0),t.id IS NOT NULL,coalesce(g.scope,''),coalesce(g.plain,0) FROM subs s LEFT JOIN grants g ON s.id=g.id LEFT JOIN suboptions o ON s.id=o.id LEFT JOIN schedule t ON t.id=s.id")
			if e != nil {
				return nil, core.Offline
			}
			defer rows.Close()
			for rows.Next() {
				var sub core.Subscription
				var id string
				var scheduled bool
				if rows.Scan(&id, &sub.Name, &sub.Interval, &sub.Disabled, &scheduled, &sub.Scope, &sub.PlainHTTP) != nil {
					return nil, core.Offline
				}
				if !scheduled {
					sub.Interval = 0
				}
				sub.URL = read(s.dir + "/sub-" + id)
				q.Subs = append(q.Subs, sub)
			}
		} else {
			q.Passphrase = ""
		}
		d, e := core.Call(q)
		return M{"Archive": d}, e
	case "POST restore/plan":
		if i.Archive.Checksum != "" {
			if i.Section == "subscriptions" {
				v, e := q.Archive.Open(q.Passphrase)
				if e != nil {
					return nil, e
				}
				names := []string{}
				for _, sub := range v.Subscriptions {
					if (core.Grant{Scope: sub.Scope, PlainHTTP: sub.PlainHTTP}).ValidateSource(sub.URL) != nil || sub.Name == "" || len(sub.Name) > 80 || strings.Contains(sub.Name, "://") || sub.Interval < 0 || sub.Interval > 720 {
						return nil, core.Invalid
					}
					names = append(names, sub.Name)
				}
				if i.Confirm != "import"+q.Archive.Checksum {
					return M{"subscriptions": names}, nil
				}
				return s.importSubs(v.Subscriptions)
			}
			q.Op = "restore"
			return core.Call(q)
		}
		if !ValidLegacyBackup(i.Backup, i.Checksum) {
			return nil, core.Invalid
		}
		q.Settings = i.Backup.Settings
		q.Op = "plan"
	case "POST changes/plan", "PUT mesh/settings", "PUT proxy/settings", "PUT network/dns", "PUT network/policies":
		q.Op = "plan"
		if method == "PUT" {
			q.Settings.Kind = a[0]
		}
		if q.Settings.Kind == "proxy" && strings.Contains(q.Settings.YAML, "proxy-providers") {
			select {
			case s.fetch <- true:
				defer func() { <-s.fetch }()
			default:
				return nil, rateLimit
			}
			raw, e := core.ResolveGranted(q.Settings.YAML, s.grants())
			if e != nil {
				return nil, e
			}
			q.Settings.YAML = raw
		}
	default:
		if a[0] == "subscriptions" {
			return s.subs(method, a, i)
		}
		if len(a) == 2 && a[0] == "changes" && method == "GET" {
			d, e := core.Call(core.Request{Op: "status"})
			if e != nil {
				return nil, e
			}
			if d.(map[string]any)["id"] != a[1] {
				return nil, missing
			}
			return d, nil
		}
		if len(a) == 3 && a[0] == "changes" && method == "POST" && (a[2] == "apply" || a[2] == "confirm" || a[2] == "rollback") {
			q.Op = a[2]
			q.ID = a[1]
			return s.changeIP(q, i.localHost)
		} else if len(a) == 4 && a[0] == "proxy" && a[1] == "groups" && a[3] == "selection" && method == "PUT" {
			q.Op = "select"
			q.ID = a[2]
		} else if len(a) == 4 && a[0] == "proxy" && a[1] == "nodes" && a[3] == "test" && method == "POST" {
			q.Op = "delay"
			q.ID = a[2]
		} else {
			return nil, missing
		}
	}
	return core.Call(q)
}
func (s *Server) subs(method string, a []string, i Input) (any, error) {
	if len(a) == 1 && method == "GET" {
		rows, e := s.db.Query("SELECT s.id,s.name,s.updated,coalesce(t.due,0),coalesce(t.failures,0),coalesce(o.hours,24),coalesce(o.disabled,0),coalesce(g.scope,''),coalesce(g.plain,0),coalesce(l.ts,0),coalesce(l.result,'') FROM subs s LEFT JOIN grants g ON s.id=g.id LEFT JOIN subresult l ON s.id=l.id LEFT JOIN schedule t ON t.id=s.id LEFT JOIN suboptions o ON s.id=o.id ORDER BY s.name")
		if e != nil {
			return nil, core.Offline
		}
		defer rows.Close()
		out := []M{}
		for rows.Next() {
			var id, n string
			var ts, due, fail, hours int64
			var disabled, plain bool
			var scope, result string
			var attempted int64
			if rows.Scan(&id, &n, &ts, &due, &fail, &hours, &disabled, &scope, &plain, &attempted, &result) != nil {
				return nil, core.Offline
			}
			out = append(out, M{"id": id, "name": n, "links": core.IsVLESS(read(s.dir + "/sub-" + id)), "scope": scope, "plain": plain, "attempted": attempted, "result": result, "updated": ts, "due": due, "failures": fail, "hours": hours, "disabled": disabled, "previous": read(s.dir+"/sub-"+id+".previous") != ""})
		}
		return out, nil
	}
	id := core.Token()
	if len(a) > 1 {
		id = a[1]
		if !regexp.MustCompile("^[0-9a-f]{48}$").MatchString(id) {
			return nil, missing
		}
	}
	path := s.dir + "/sub-" + id
	if len(a) < 3 {
		s.subMu.Lock()
		defer s.subMu.Unlock()
	}
	if len(a) == 2 && method == "DELETE" {
		if _, e := s.db.Exec("DELETE FROM subs WHERE id=?", id); e != nil {
			return nil, core.Offline
		}
		s.db.Exec("DELETE FROM schedule WHERE id=?", id)
		s.db.Exec("DELETE FROM suboptions WHERE id=?", id)
		s.db.Exec("DELETE FROM grants WHERE id=?", id)
		s.db.Exec("DELETE FROM subresult WHERE id=?", id)
		os.Remove(path + ".previous")
		os.Remove(path + ".cache")
		os.Remove(path)
		return true, nil
	}
	if len(a) == 1 && method == "POST" || len(a) == 2 && method == "PUT" {
		i.URL = strings.TrimSpace(i.URL)
		previous := read(path)
		if method == "PUT" {
			if previous == "" {
				return nil, missing
			}
			if i.URL == "" {
				i.URL = previous
			}
		}
		if i.Interval == 0 {
			i.Interval = 24
		}
		if i.Interval < 1 || i.Interval > 720 {
			return nil, core.Invalid
		}
		grant := core.Grant{Scope: i.Scope, PlainHTTP: i.PlainHTTP}
		if (i.Scope != "" || i.PlainHTTP) && i.Confirm != "authorize-source" {
			return nil, errors.New("请明确确认订阅来源权限")
		}
		if e := grant.ValidateSource(i.URL); e != nil {
			return nil, e
		}
		if core.IsVLESS(i.URL) && i.Daily {
			return nil, errors.New("VLESS 链接仅支持手动导入，请关闭定期拉取")
		}
		if len(i.Name) > 80 || i.Name == "" || strings.Contains(i.Name, "://") {
			return nil, core.Invalid
		}
		var count int
		if s.db.QueryRow("SELECT count(*) FROM subs WHERE id!=?", id).Scan(&count) != nil || count >= 16 {
			return nil, core.Conflict
		}
		var duplicate int
		rows, e := s.db.Query("SELECT id FROM subs WHERE id!=?", id)
		if e != nil {
			return nil, core.Offline
		}
		for rows.Next() {
			var other string
			if rows.Scan(&other) == nil && read(s.dir+"/sub-"+other) == i.URL {
				duplicate++
			}
		}
		rows.Close()
		if duplicate > 0 {
			return nil, errors.New("此地址已登记，请修改已有订阅")
		}
		var original core.Grant
		s.db.QueryRow("SELECT scope,plain FROM grants WHERE id=?", id).Scan(&original.Scope, &original.PlainHTTP)
		changed := i.URL != previous || grant != original
		if changed {
			if _, e := s.db.Exec("DELETE FROM grants WHERE id=?", id); e != nil {
				return nil, core.Offline
			}
			s.db.Exec("DELETE FROM subresult WHERE id=?", id)
			if core.Atomic(path, []byte(i.URL)) != nil {
				return nil, core.Offline
			}
			os.Remove(path + ".cache")
			os.Remove(path + ".previous")
		}
		_, e = s.db.Exec("INSERT INTO subs VALUES(?,?,0) ON CONFLICT(id) DO UPDATE SET name=excluded.name,updated=CASE WHEN ? THEN 0 ELSE updated END", id, i.Name, changed)
		if e != nil {
			return nil, core.Offline
		}
		if _, e = s.db.Exec("INSERT OR REPLACE INTO suboptions VALUES(?,?,?)", id, i.Interval, i.Disabled); e != nil {
			return nil, core.Offline
		}
		if _, e = s.db.Exec("INSERT OR REPLACE INTO grants VALUES(?,?,?)", id, i.Scope, i.PlainHTTP); e != nil {
			return nil, core.Offline
		}
		if i.Daily && !i.Disabled {
			if _, e := s.db.Exec("INSERT OR REPLACE INTO schedule VALUES(?,unixepoch()+60,0)", id); e != nil {
				return nil, core.Offline
			}
		} else {
			s.db.Exec("DELETE FROM schedule WHERE id=?", id)
		}
		return id, nil
	}
	if len(a) == 3 && (a[2] == "test" || a[2] == "refresh" || a[2] == "cached" || a[2] == "previous") && method == "POST" {
		var off bool
		s.db.QueryRow("SELECT disabled FROM suboptions WHERE id=?", id).Scan(&off)
		if off {
			return nil, core.Conflict
		}
		var b string
		var e error
		if a[2] == "test" {
			b, e = s.fetchSub(id, true)
			if e != nil {
				return nil, e
			}
			profile, e := core.Parse(b)
			if e != nil {
				return nil, e
			}
			return M{"tested": true, "nodes": len(profile.Proxies), "groups": len(profile.Groups), "rules": len(profile.Rules)}, nil
		}
		if a[2] == "refresh" {
			b, e = s.pull(id)
			if e != nil {
				return nil, e
			}
		} else {
			if a[2] == "previous" {
				b = read(path + ".previous")
			} else {
				b = read(path + ".cache")
			}
			if b == "" {
				return nil, core.Invalid
			}
		}
		i.Settings = core.Settings{Kind: "proxy", Edit: "subscription", YAML: b}
		i.Op = "plan"
		return core.Call(i.Request)
	}
	return nil, missing
}
func Listen(addr string, dir string, assets http.Handler, cert, key string) error {
	host, _, e := net.SplitHostPort(addr)
	ip := net.ParseIP(host)
	allowed, allowErr := netip.ParsePrefix(os.Getenv("GW560_ALLOWED_CIDR"))
	tail := netip.MustParsePrefix("100.64.0.0/10")
	local, parseErr := netip.ParseAddr(host)
	if e != nil || parseErr != nil || ip == nil || !ip.IsLoopback() && ((!ip.IsPrivate() && !tail.Contains(local)) || cert == "" || key == "" || allowErr != nil || allowed.Bits() == 0) {
		return core.Invalid
	}
	s, e := New(dir, addr)
	if e != nil {
		return e
	}
	if !ip.IsLoopback() && !s.ready() {
		return errors.New("请先通过回环地址初始化")
	}
	s.assets = assets
	if ip.IsLoopback() && dir == core.Web && read("/etc/560-gateway/lan-name") != "" {
		go s.watchLAN()
	}
	if s.ready() && s.restoreAccess() != nil {
		println("附加 HTTPS 入口暂不可用，将自动重试，请检查网卡地址、系统时间和证书")
		go func() {
			for delay := time.Second; ; delay = min(2*delay, 30*time.Second) {
				time.Sleep(delay)
				if s.restoreAccess() == nil {
					println("附加 HTTPS 入口已恢复或配置已更新")
					return
				}
			}
		}()
	}
	go s.watchIP()
	go s.schedule()
	go s.scheduleReleases()
	mux := http.NewServeMux()
	mux.Handle("/api/v1/", s)
	mux.Handle("/", assets)
	srv := http.Server{ConnContext: markConnection, Addr: addr, ReadTimeout: 15 * time.Second, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 140 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16384, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != addr {
			http.Error(w, "Forbidden", 403)
			return
		}
		if !ip.IsLoopback() {
			h, _, _ := net.SplitHostPort(r.RemoteAddr)
			src, err := netip.ParseAddr(h)
			if err != nil || !allowed.Contains(src) || (!src.IsPrivate() && !tail.Contains(src)) {
				http.Error(w, "Forbidden", 403)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})}
	if cert != "" {
		return srv.ListenAndServeTLS(cert, key)
	}
	return srv.ListenAndServe()
}
