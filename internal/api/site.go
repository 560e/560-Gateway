package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"gateway560/internal/core"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Site contains only public branding. It is returned before login.
type Site struct {
	Name        string `json:"name"`
	Headline    string `json:"headline"`
	Description string `json:"description"`
	LoginHint   string `json:"loginHint"`
	Copyright   string `json:"copyright"`
	Filing      string `json:"filing"`
	Color       string `json:"color"`
	Revision    int    `json:"revision"`
}

var defaultSite = Site{
	Name: "五六零人工智能网络平台", Headline: "让设备随时互联",
	Description: "异地组网 · 智能代理 · 设备管理", LoginHint: "使用此网关的本地账户登录",
	Copyright: "© 2026 五六零人工智能", Color: "#0857ef",
}

func (v *Site) validate() error {
	for _, f := range []struct {
		value    *string
		limit    int
		required bool
	}{
		{&v.Name, 32, true}, {&v.Headline, 48, true}, {&v.Description, 120, false}, {&v.LoginHint, 100, false}, {&v.Copyright, 96, true}, {&v.Filing, 64, false},
	} {
		t := strings.TrimSpace(*f.value)
		if (f.required && t == "") || utf8.RuneCountInString(t) > f.limit || strings.IndexFunc(t, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) || r == '<' || r == '>' }) >= 0 {
			return errors.New("请核对站点信息长度，使用单行纯文本")
		}
		*f.value = t
	}
	if !regexp.MustCompile("^#[0-9a-fA-F]{6}$").MatchString(v.Color) || v.Revision < 0 {
		return errors.New("请使用六位十六进制站点颜色")
	}
	v.Color = strings.ToLower(v.Color)
	return nil
}

func (s *Server) site() (Site, error) {
	var raw string
	err := s.db.QueryRow("SELECT data FROM site WHERE id=1").Scan(&raw)
	if err == sql.ErrNoRows {
		return defaultSite, nil
	}
	var v Site
	if err != nil || json.Unmarshal([]byte(raw), &v) != nil || v.validate() != nil {
		return Site{}, errors.New("读取站点信息失败")
	}
	return v, nil
}
func (s *Server) saveSite(v Site) (Site, error) {
	if err := v.validate(); err != nil {
		return Site{}, err
	}
	old := v.Revision
	v.Revision++
	var result sql.Result
	var err error
	if old == 0 {
		result, err = s.db.Exec("INSERT INTO site(id,version,data) VALUES(1,?,?) ON CONFLICT(id) DO NOTHING", v.Revision, string(core.JSON(v)))
	} else {
		result, err = s.db.Exec("UPDATE site SET version=?,data=? WHERE id=1 AND version=?", v.Revision, string(core.JSON(v)), old)
	}
	if err != nil {
		return Site{}, errors.New("站点设置写入失败")
	}
	if n, e := result.RowsAffected(); e != nil || n != 1 {
		return Site{}, errors.New("站点信息已被其他管理员修改，请刷新后重新编辑")
	}
	return v, nil
}
