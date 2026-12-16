package api

import (
	"encoding/json"
	"fmt"
	"gateway560/internal/core"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Only final numeric releases from the official repositories are eligible.
var stable = regexp.MustCompile(`(?:^|[ v])([0-9]+)\.([0-9]+)\.([0-9]+)(?:$| )`)

func compareRelease(local, tag string) string {
	a, b := stable.FindStringSubmatch(local), stable.FindStringSubmatch(tag)
	if len(b) != 4 || tag != "v"+strings.Join(b[1:], ".") {
		return "版本信息不可用"
	}
	if len(a) != 4 {
		return "未安装或无法识别"
	}
	for i := 1; i <= 3; i++ {
		x, err := strconv.ParseUint(a[i], 10, 32)
		y, e := strconv.ParseUint(b[i], 10, 32)
		if err != nil || e != nil {
			return "版本信息不可用"
		}
		if x < y {
			return "上游有新版本"
		}
		if x > y {
			return "本机版本较新"
		}
	}
	return "已是当前稳定版"
}
func releases() ([]M, error) {
	installed, e := core.Call(core.Request{Op: "components"})
	if e != nil {
		return nil, e
	}
	versions, ok := installed.(map[string]any)
	if !ok {
		return nil, core.Offline
	}
	c := http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32768}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	rows := []M{}
	for _, pkg := range []struct{ k, repo string }{{"tailscale", "tailscale/tailscale"}, {"mihomo", "MetaCubeX/mihomo"}} {
		row := M{"name": pkg.k, "status": "无法获取上游版本"}
		rows = append(rows, row)
		req, _ := http.NewRequest("GET", "https://api.github.com/repos/"+pkg.repo+"/releases/latest", nil)
		req.Header.Set("User-Agent", "560-gateway-version-check")
		res, e := c.Do(req)
		if e != nil {
			continue
		}
		var r struct {
			Tag               string `json:"tag_name"`
			Draft, Prerelease bool
		}
		err := json.NewDecoder(io.LimitReader(res.Body, 512<<10)).Decode(&r)
		res.Body.Close()
		if res.StatusCode != 200 || err != nil || r.Draft || r.Prerelease {
			continue
		}
		label := compareRelease(fmt.Sprint(versions[pkg.k]), r.Tag)
		if label != "版本信息不可用" {
			row["tag"] = r.Tag
		}
		row["status"] = label
	}
	return rows, nil
}

type componentPolicy struct {
	Available string
	Newer     bool
	Auto      bool
	Tag       string
	Checked   int64
	Result    string
}

func (s *Server) componentPolicies() (map[string]componentPolicy, error) {
	rows, err := s.db.Query("SELECT name,auto,tag,checked,result FROM component_policy")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]componentPolicy{}
	for rows.Next() {
		var name string
		var p componentPolicy
		if err := rows.Scan(&name, &p.Auto, &p.Tag, &p.Checked, &p.Result); err != nil {
			return nil, err
		}
		out[name] = p
	}
	return out, rows.Err()
}

func (s *Server) checkReleases() (any, error) {
	if !s.releaseMu.TryLock() {
		return nil, core.Conflict
	}
	defer s.releaseMu.Unlock()
	rows, err := releases()
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		tag, _ := row["tag"].(string)
		if _, err = s.db.Exec("UPDATE component_policy SET checked=unixepoch(), tag=? WHERE name=?", tag, row["name"]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func eligible(name string, v map[string]any, tag string) bool {
	version, _ := v[name].(string)
	return (name == "tailscale" || name == "mihomo") && compareRelease(version, tag) == "上游有新版本"
}

func (s *Server) maintainComponent(name, day string, call func(core.Request) (any, error)) {
	var tag string
	if s.db.QueryRow("SELECT tag FROM component_policy WHERE name=? AND auto=1 AND attempted<>? AND tag!=''", name, day).Scan(&tag) != nil {
		return
	}
	raw, err := call(core.Request{Op: "components"})
	v, ok := raw.(map[string]any)
	if err != nil || !ok {
		return
	}
	if !eligible(name, v, tag) {
		s.db.Exec("UPDATE component_policy SET attempted=?,result='' WHERE name=?", day, name)
		return
	}
	current, err := call(core.Request{Op: "status"})
	status, _ := current.(map[string]any)
	rev, ok := status["revision"].(float64)
	if err != nil || !ok {
		return
	}
	// Claim once per maintenance window, rechecking the user's toggle.
	res, err := s.db.Exec("UPDATE component_policy SET attempted=?,result='更新未完成' WHERE name=? AND auto=1 AND attempted<>?", day, name, day)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return
	}
	path := "components/" + name + "/update"
	updated, err := call(core.Request{Op: "component/update", ID: name, Digest: tag, Confirm: path, Expected: int(rev)})
	result, code := "已自动更新", 200
	after, _ := updated.(map[string]any)

	if err != nil {
		result = "暂未更新，请检查维护条件"
		code = 409
	} else if compareRelease(fmt.Sprint(after[name]), tag) != "已是当前稳定版" {
		result = "更新后版本待核对"
		code = 500
	}
	s.db.Exec("UPDATE component_policy SET result=? WHERE name=? AND auto=1", result, name)
	s.db.Exec("INSERT INTO audit(ts,actor,action,result) VALUES(unixepoch(),'scheduler',?,?)", path, code)
}

func (s *Server) scheduleReleases() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for ; ; <-ticker.C {
		if !s.ready() {
			continue
		}
		var due int
		if s.db.QueryRow("SELECT count(*) FROM component_policy WHERE checked<=unixepoch()-CASE WHEN tag='' THEN 3600 ELSE 86400 END").Scan(&due) == nil && due > 0 {
			_, _ = s.checkReleases()
		}
		now := time.Now()
		if now.Hour() == 4 {
			for _, name := range []string{"tailscale", "mihomo"} {
				s.maintainComponent(name, now.Format("2006-01-02"), core.Call)
			}
		}
	}
}

func annotatePolicies(policies map[string]componentPolicy, v map[string]any) {
	for name, p := range policies {
		p.Available = ""
		p.Newer = eligible(name, v, p.Tag)
		if p.Newer {
			p.Available = p.Tag
		}
		policies[name] = p
	}
}
