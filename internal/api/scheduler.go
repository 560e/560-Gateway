package api

import (
	"errors"
	"gateway560/internal/core"
	"maps"
	"math/rand/v2"
	"os"
	"time"
)

// Periodic refresh stages a single bounded candidate. Applying it still requires review.
func (s *Server) schedule() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		var id string
		if s.db.QueryRow("SELECT id FROM schedule WHERE due<=unixepoch() ORDER BY due LIMIT 1").Scan(&id) == nil {
			_, _ = s.pull(id)
		}
	}
}
func (s *Server) pull(id string) (string, error) { return s.fetchSub(id, false) }
func (s *Server) fetchSub(id string, test bool) (string, error) {
	select {
	case s.fetch <- true:
		defer func() { <-s.fetch }()
	default:
		return "", errors.New("limit")
	}
	path := s.dir + "/sub-" + id
	s.subMu.Lock()
	raw := read(path)
	grants := s.grants()
	s.subMu.Unlock()
	data, err := core.FetchGranted(raw, grants)
	s.subMu.Lock()
	defer s.subMu.Unlock()
	if read(path) != raw || !maps.Equal(grants, s.grants()) {
		return "", core.Conflict
	}
	var off bool
	s.db.QueryRow("SELECT disabled FROM suboptions WHERE id=?", id).Scan(&off)
	if off {
		return "", core.Conflict
	}
	result := "更新成功"
	if test {
		result = "测试通过，未修改缓存"
	}
	if err != nil {
		result = err.Error()
	}
	if raw != "" {
		s.db.Exec("INSERT OR REPLACE INTO subresult VALUES(?,unixepoch(),?)", id, result)
	}
	if test {
		return data, err
	}
	if old := read(path + ".cache"); err == nil && old != "" && old != data {
		if core.Atomic(path+".previous", []byte(old)) != nil {
			return "", core.Offline
		}
	}
	if err == nil && core.Atomic(path+".cache", []byte(data)) != nil {
		err = core.Offline
	}
	jitter := rand.IntN(300)
	if err != nil {
		s.db.Exec("UPDATE schedule SET failures=min(8,failures+1),due=unixepoch()+min(86400,900*(1<<failures))+? WHERE id=?", jitter, id)
		return "", err
	}
	s.db.Exec("UPDATE subs SET updated=unixepoch() WHERE id=?", id)
	s.db.Exec("UPDATE schedule SET failures=0,due=unixepoch()+3600*coalesce((SELECT hours FROM suboptions WHERE id=?),24)+? WHERE id=?", id, jitter, id)
	return data, nil
}

func (s *Server) importSubs(subs []core.Subscription) (any, error) {
	s.subMu.Lock()
	defer s.subMu.Unlock()
	tx, e := s.db.Begin()
	if e != nil {
		return nil, core.Offline
	}
	defer tx.Rollback()
	var count int
	if tx.QueryRow("SELECT count(*) FROM subs").Scan(&count) != nil || count+len(subs) > 16 {
		return nil, core.Conflict
	}
	var staged []string
	defer func() {
		for _, path := range staged {
			os.Remove(path)
		}
	}()
	for _, sub := range subs {
		id := core.Token()
		path := s.dir + "/sub-" + id
		if core.Atomic(path, []byte(sub.URL)) != nil {
			return nil, core.Offline
		}
		staged = append(staged, path)
		if _, e = tx.Exec("INSERT INTO grants VALUES(?,?,?)", id, sub.Scope, sub.PlainHTTP); e != nil {
			return nil, core.Offline
		}
		if _, e = tx.Exec("INSERT INTO subs VALUES(?,?,0)", id, sub.Name); e != nil {
			return nil, core.Offline
		}
		if _, e = tx.Exec("INSERT INTO suboptions VALUES(?,?,1)", id, max(1, sub.Interval)); e != nil {
			return nil, core.Offline
		}
	}
	if tx.Commit() != nil {
		return nil, core.Offline
	}
	staged = nil
	return len(subs), nil
}

func (s *Server) providers() map[string]bool {
	out := map[string]bool{}
	for u := range s.grants() {
		out[u] = true
	}
	return out
}
func (s *Server) grants() map[string]core.Grant {
	out := map[string]core.Grant{}
	rows, e := s.db.Query("SELECT s.id,coalesce(g.scope,''),coalesce(g.plain,0) FROM subs s LEFT JOIN grants g ON g.id=s.id WHERE s.id NOT IN (SELECT id FROM suboptions WHERE disabled=1) LIMIT 16")
	if e != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var g core.Grant
		if rows.Scan(&id, &g.Scope, &g.PlainHTTP) == nil {
			u := read(s.dir + "/sub-" + id)
			if !core.IsVLESS(u) && g.Valid(u) {
				out[u] = g
			}
		}
	}
	return out
}
