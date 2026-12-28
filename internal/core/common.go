// Package core defines the small, typed control protocol shared by the three binaries.
package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const Version = "1.0.0-alpha.28"
const Socket = "/run/560-gateway/control.sock"
const State = "/var/lib/560-gateway/agent"
const Web = "/var/lib/560-gateway/web"
const ProxyDir = "/var/lib/560-gateway/profile"
const Binary = "/usr/lib/560-gateway/mihomo"

type Map map[string]any

var Invalid = errors.New("配置无效或超出支持范围")
var Offline = errors.New("服务不可用，请检查组件和授权")
var Conflict = errors.New("状态已变化或存在冲突，请重新预览")

func Token() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func Hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func JSON(v any) []byte    { b, _ := json.Marshal(v); return b }
func Atomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	f, e := os.CreateTemp(dir, ".stage-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func Run(seconds int, bin string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds)*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, args...)
	p, e := c.StdoutPipe()
	if e != nil {
		return nil, Offline
	}
	if c.Start() != nil {
		return nil, Offline
	}
	b, e := io.ReadAll(io.LimitReader(p, 4<<20))
	p.Close()
	err := c.Wait()
	if e != nil || err != nil || len(b) >= 4<<20 {
		return b, Offline
	}
	return b, nil
}

type Request struct {
	ConnectedAt         int64
	RequireSSH          bool
	Timeout             int
	Archive             Archive
	Subs                []Subscription
	Passphrase, Section string

	Op, ID, Digest, Confirm           string
	Expected                          int `json:"expected_revision"`
	Settings                          Settings
	Key, Server, Hostname, Peer, Node string
	AuthorizeServer                   string
	Force                             bool
}
type Device struct {
	IP, MAC, Name, Policy, Failure string
	DNS                            bool
}
type Acceleration struct {
	Enabled, Concurrent, CacheDNS, FastOpen, KeepAlive bool
	Multiplex                                          string
}

type Settings struct {
	WorkMode                                                                   string        `json:",omitempty"`
	IPv6, SmartDNS                                                             bool          `json:",omitempty"`
	AutoIPv6                                                                   bool          `json:",omitempty"`
	Acceleration                                                               *Acceleration `json:",omitempty"`
	Routing                                                                    *RoutePolicy  `json:",omitempty"`
	Gateway                                                                    bool          `json:",omitempty"`
	meshMode                                                                   string
	inspect                                                                    bool
	ViaNode                                                                    string     `json:",omitempty"`
	Bindings                                                                   []LinkPeer `json:",omitempty"`
	TransportEdit                                                              bool       `json:",omitempty"`
	ControllerPort, TProxyPort, DNSPort                                        int        `json:",omitempty"`
	ProxyDNS, DNSFallback, TailDomain, TailResolver, ReverseCIDR, InternalTest string     `json:",omitempty"`
	ViaProxy                                                                   bool       `json:",omitempty"`
	Edit, Original                                                             string
	Item                                                                       Node
	Rules                                                                      []string

	Clients                              []Device
	Tags                                 []string
	Router, Domain, Resolver, TestDomain string
	Cache                                int
	Transparent                          bool
	Listener                             string

	Kind                               string
	Routes                             []string
	Exit, AcceptDNS, AcceptRoutes      bool
	Enabled                            bool
	YAML, Mode, LAN, Password          string
	Port                               int
	Devices                            []string
	ProbeQUIC                          bool `json:",omitempty"`
	Interface, CIDR, Failure, Upstream string
	IPv4, DNS, NAT                     bool
}
type Response struct {
	Data  any
	Error string
}

func Call(q Request) (any, error) {
	c, e := net.DialTimeout("unix", Socket, time.Second)
	if e != nil {
		return nil, Offline
	}
	defer c.Close()
	timeout := 105 * time.Second
	if q.Op == "component/update" {
		timeout = 350 * time.Second
	}
	c.SetDeadline(time.Now().Add(timeout))
	if json.NewEncoder(c).Encode(q) != nil {
		return nil, Offline
	}
	var r Response
	if json.NewDecoder(io.LimitReader(c, 8<<20)).Decode(&r) != nil {
		return nil, Offline
	}
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	return r.Data, nil
}

func (s Settings) transparentPort() int {
	if s.TProxyPort == 0 {
		return 7893
	}
	return s.TProxyPort
}
func (s Settings) controllerPort() int {
	if s.ControllerPort == 0 {
		return 9090
	}
	return s.ControllerPort
}
func (s Settings) dnsPort() int {
	if s.DNSPort == 0 {
		return 1053
	}
	return s.DNSPort
}
