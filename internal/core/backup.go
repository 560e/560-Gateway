package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/argon2"
	"os"
)

type Snapshot struct {
	Version              int
	Host                 string
	Revision             int
	Proxy, Network, Mesh Settings
	Subscriptions        []Subscription
}
type Subscription struct {
	Name, URL string
	Scope     string
	PlainHTTP bool
	Interval  int
	Disabled  bool
}
type Archive struct {
	Snapshot             *Snapshot `json:",omitempty"`
	Salt, Nonce, Payload []byte    `json:",omitempty"`
	Checksum             string
}

func crypt(pass string, salt []byte) (cipher.AEAD, error) {
	if len([]rune(pass)) < 12 || len(pass) > 256 || len(salt) != 16 {
		return nil, Invalid
	}
	b, e := aes.NewCipher(argon2.IDKey([]byte(pass), salt, 3, 32768, 1, 32))
	if e != nil {
		return nil, Invalid
	}
	return cipher.NewGCM(b)
}
func pack(v Snapshot, pass string) (Archive, error) {
	var a Archive
	if pass == "" {
		v.Proxy.YAML = ""
		v.Proxy.Password = ""
		v.Subscriptions = nil
		a.Snapshot = &v
	} else {
		a.Salt = make([]byte, 16)
		rand.Read(a.Salt)
		box, e := crypt(pass, a.Salt)
		if e != nil {
			return a, e
		}
		a.Nonce = make([]byte, box.NonceSize())
		rand.Read(a.Nonce)
		a.Payload = box.Seal(nil, a.Nonce, JSON(v), []byte("gw560/v2"))
	}
	a.Checksum = Hash(JSON(a))
	return a, nil
}
func (a Archive) Open(pass string) (Snapshot, error) {
	var v Snapshot
	checksum := a.Checksum
	a.Checksum = ""
	if checksum != Hash(JSON(a)) {
		return v, errors.New("备份摘要校验失败")
	}
	if a.Snapshot != nil {
		v = *a.Snapshot
		if len(a.Payload) > 0 || v.Proxy.YAML != "" || v.Proxy.Password != "" || len(v.Subscriptions) > 0 {
			return v, Invalid
		}
	} else {
		box, e := crypt(pass, a.Salt)
		if e != nil || len(a.Nonce) != box.NonceSize() {
			return v, Invalid
		}
		b, e := box.Open(nil, a.Nonce, a.Payload, []byte("gw560/v2"))
		if e != nil || json.Unmarshal(b, &v) != nil {
			return v, errors.New("备份口令错误或密文已损坏")
		}
	}
	host, _ := os.Hostname()
	if v.Version != 2 || v.Host != host || len(v.Subscriptions) > 16 {
		return v, errors.New("设备或备份版本不一致")
	}
	return v, nil
}
func (j *Journal) backup(q Request) (any, error) {
	if active(j.Change.Status) {
		return nil, Conflict
	}
	name, _ := os.Hostname()
	v := Snapshot{Version: 2, Host: name, Revision: j.Revision, Proxy: j.Proxy, Network: j.Network, Subscriptions: q.Subs}
	if exists("/etc/560-gateway/manage-mesh") {
		v.Mesh, _ = prefs()
	}
	return pack(v, q.Passphrase)
}
func (j *Journal) restore(q Request) (any, error) {
	v, e := q.Archive.Open(q.Passphrase)
	if e != nil {
		return nil, e
	}
	switch q.Section {
	case "proxy":
		q.Settings = v.Proxy
	case "network":
		q.Settings = v.Network
	case "mesh":
		q.Settings = v.Mesh
	default:
		return nil, Invalid
	}
	if q.Settings.Kind != q.Section {
		return nil, errors.New("该备份中没有所选模块的配置")
	}
	return j.plan(q)
}
