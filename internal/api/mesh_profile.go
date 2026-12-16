package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"gateway560/internal/core"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// MeshProfile is a draft. Only the Agent can authorize a connection or apply routes.
// Key material stays outside this type, including when returning a saved profile.
type MeshProfile struct {
	Revision, Server, Hostname string
	Tags                       []string
	HasKey, Force              bool
	Policy                     *MeshPolicy
}

// Preserve omitted flags. Saving offline must not reset unrelated preferences.
type MeshPolicy struct {
	Routes       *[]string `json:",omitempty"`
	Exit         *bool     `json:",omitempty"`
	AcceptDNS    *bool     `json:",omitempty"`
	AcceptRoutes *bool     `json:",omitempty"`
}

var (
	meshLabel    = regexp.MustCompile("^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$")
	meshTag      = regexp.MustCompile("^tag:[a-z][a-z0-9-]{0,62}$")
	meshKeyError = errors.New("无法读取组网密钥，请重新输入密钥并保存")
	meshConflict = errors.New("组网配置已修改，请刷新后重新编辑")
)

func validControl(raw string) bool {
	if raw == "" {
		return true
	} // built-in Tailscale control
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || raw != "https://"+u.Host || u.User != nil || u.Hostname() == "" || len(u.Hostname()) > 253 || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return false
		}
	}
	if strings.HasPrefix(u.Host, "[") {
		ip, err := netip.ParseAddr(u.Hostname())
		return err == nil && ip.Is6() && ip.Zone() == ""
	}
	for _, label := range strings.Split(u.Hostname(), ".") {
		if !meshLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func (p *MeshProfile) validate() error {
	p.Server = strings.TrimSuffix(strings.TrimSpace(p.Server), "/")
	if !validControl(p.Server) {
		return errors.New("控制面请填写 HTTPS 根地址，或留空使用官方 Tailscale")
	}
	if p.Hostname != "" && !meshLabel.MatchString(p.Hostname) {
		return errors.New("请核对主机名")
	}
	if len(p.Tags) > 16 {
		return core.Invalid
	}
	for _, tag := range p.Tags {
		if !meshTag.MatchString(tag) {
			return errors.New("请核对节点标签")
		}
	}
	if p.Policy != nil && p.Policy.Routes != nil {
		if len(*p.Policy.Routes) > 16 {
			return core.Invalid
		}
		seen := map[string]bool{}
		for _, r := range *p.Policy.Routes {
			n, err := netip.ParsePrefix(r)
			if err != nil || !n.Addr().Is4() || !n.Addr().IsPrivate() || n != n.Masked() || seen[r] {
				return errors.New("请核对子网，使用不重复的私有 IPv4 网段")
			}
			seen[r] = true
		}
	}
	return nil
}

// The local wrapping key is separate from SQLite and never included in settings exports.
func (s *Server) profileCipher(create bool) (cipher.AEAD, error) {
	path := s.dir + "/mesh-profile.key"
	key, err := os.ReadFile(path)
	if create && errors.Is(err, os.ErrNotExist) {
		key = make([]byte, 32)
		rand.Read(key)
		err = core.Atomic(path, key)
	}
	if err != nil || len(key) != 32 {
		return nil, meshKeyError
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, meshKeyError
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (s *Server) readProfile() (MeshProfile, []byte, error) {
	var p MeshProfile
	var data, secret []byte
	err := s.db.QueryRow("SELECT data,secret FROM mesh_profile WHERE id=1").Scan(&data, &secret)
	if err == sql.ErrNoRows {
		return p, nil, nil
	}
	if err != nil || json.Unmarshal(data, &p) != nil || p.Revision == "" || p.validate() != nil {
		return MeshProfile{}, nil, errors.New("读取组网配置失败")
	}
	p.HasKey = len(secret) > 0
	return p, secret, nil
}

func (s *Server) meshProfile(method string, i Input) (MeshProfile, error) {
	s.profileMu.Lock()
	defer s.profileMu.Unlock()
	old, secret, err := s.readProfile()
	if err != nil || method == "GET" {
		return old, err
	}
	p := i.Profile
	if p.Revision != old.Revision {
		return MeshProfile{}, meshConflict
	}
	if method == "DELETE" {
		if old.Revision == "" {
			return MeshProfile{}, meshConflict
		}
		if _, err = s.db.Exec("DELETE FROM mesh_profile WHERE id=1"); err != nil {
			return MeshProfile{}, errors.New("删除组网配置失败")
		}
		return MeshProfile{}, nil
	}
	if method != "PUT" {
		return MeshProfile{}, missing
	}
	if err = p.validate(); err != nil {
		return MeshProfile{}, err
	}
	if i.UseSavedKey {
		if i.Key != "" || !old.HasKey || old.Server != p.Server {
			return MeshProfile{}, errors.New("无法沿用原密钥，请输入新密钥或取消沿用")
		}
	} else {
		secret = nil
		if i.Key != "" {
			if len(i.Key) > 512 || strings.ContainsAny(i.Key, " \t\r\n\x00") {
				return MeshProfile{}, errors.New("预授权密钥格式无效")
			}
			c, err := s.profileCipher(true)
			if err != nil {
				return MeshProfile{}, err
			}
			secret = c.Seal(nil, nil, []byte(i.Key), []byte(p.Server))
		}
	}
	p.HasKey = len(secret) > 0
	p.Revision = core.Token()
	if _, err = s.db.Exec("INSERT OR REPLACE INTO mesh_profile(id,data,secret) VALUES(1,?,?)", core.JSON(p), secret); err != nil {
		return MeshProfile{}, errors.New("写入组网配置失败")
	}
	return p, nil
}

func (s *Server) savedMeshKey(server, revision string) (string, error) {
	p, secret, err := s.readProfile()
	if err != nil {
		return "", err
	}
	if !p.HasKey || p.Revision != revision || p.Server != server {
		return "", errors.New("已保存的密钥仅可用于原控制面，请核对配置或重新导入")
	}
	c, err := s.profileCipher(false)
	if err != nil {
		return "", err
	}
	raw, err := c.Open(nil, nil, secret, []byte(server))
	if err != nil {
		return "", meshKeyError
	}
	return string(raw), nil
}
