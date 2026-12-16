package core

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

func IsVLESS(raw string) bool {
	s := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
	const scheme = "vless://"
	return len(s) >= len(scheme) && strings.EqualFold(s[:len(scheme)], scheme)
}

// Direct links are local secrets, never URL grants for remote providers.
func (g Grant) ValidateSource(raw string) error {
	if IsVLESS(raw) {
		if g != (Grant{}) {
			return errors.New("本地 VLESS 链接无需授权下载来源")
		}
		_, err := vlessYAML(raw)
		return err
	}
	if !g.Valid(raw) {
		return Invalid
	}
	return nil
}

// Only unwrap a remote response once, and only when it contains VLESS links.
func vlessText(input string) string {
	if len(input) > Max {
		return ""
	}
	s := strings.TrimSpace(strings.TrimPrefix(input, "\ufeff"))
	if IsVLESS(s) {
		return s
	}
	if len(s) < 12 || strings.ContainsAny(s, ": \t") {
		return ""
	}
	enc := base64.RawStdEncoding
	if strings.ContainsAny(s, "-_") {
		enc = base64.RawURLEncoding
	}
	if strings.HasSuffix(s, "=") {
		enc = enc.WithPadding('=')
	}
	b, err := enc.DecodeString(s)
	if err == nil && IsVLESS(string(b)) {
		return string(b)
	}
	return ""
}

var (
	vlessNameChars = regexp.MustCompile("[^\\p{L}\\p{N} _().+\\-]+")
	vlessID        = regexp.MustCompile("(?i)^([a-f0-9]{8}-([a-f0-9]{4}-){3}[a-f0-9]{12}|[a-f0-9]{32})$")
)

func vlessYAML(raw string) (string, error) {
	if len(raw) > Max || !utf8.ValidString(raw) {
		return "", Invalid
	}
	var p Profile
	used := map[string]bool{"DIRECT": true, "GLOBAL": true, "REJECT": true, "VLESS": true}
	group := Group{Name: "VLESS", Type: "select"}
	line := 0
	for data := range strings.SplitSeq(strings.TrimPrefix(raw, "\ufeff"), "\n") {
		line++
		data = strings.TrimSpace(data)
		if data == "" {
			continue
		}
		if len(p.Proxies) >= 500 {
			return "", errors.New("每份订阅最多导入 500 个节点")
		}
		n, err := parseVLESSLink(data)
		if err != nil {
			return "", fmt.Errorf("VLESS 第 %d 行：%w", line, err)
		}
		name := strings.Join(strings.Fields(vlessNameChars.ReplaceAllString(n.Name, " ")), " ")
		if name == "" || name == "." || name == ".." {
			name = "VLESS " + strconv.Itoa(len(p.Proxies)+1)
		}
		r := []rune(name)
		n.Name = strings.TrimSpace(string(r[:min(80, len(r))]))
		for idx := 2; used[n.Name]; idx++ {
			suffix := " (" + strconv.Itoa(idx) + ")"
			n.Name = strings.TrimSpace(string(r[:min(80-len(suffix), len(r))])) + suffix
		}
		used[n.Name] = true
		group.Proxies = append(group.Proxies, n.Name)
		p.Proxies = append(p.Proxies, n)
	}
	if len(p.Proxies) == 0 {
		return "", Invalid
	}
	if len(p.Proxies) > 1 {
		p.Groups = []Group{group}
	}
	b, err := yaml.Marshal(p)
	if err != nil || len(b) > Max {
		return "", errors.New("转换后的 VLESS 配置超过 1 MiB")
	}
	out := string(b)
	if _, err = parseYAML(out); err != nil {
		return "", err
	}
	return out, nil
}

// Never return parser errors containing an address, query string or credential.
func parseVLESSLink(raw string) (Node, error) {
	var n Node
	if len(raw) > 8192 || !IsVLESS(raw) {
		return n, errors.New("请每行填写一条 vless:// 链接，单条最多 8192 字节")
	}
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || !vlessID.MatchString(u.User.Username()) || !hostOK(u.Hostname()) || u.Path != "" && u.Path != "/" || !utf8.ValidString(u.Fragment) {
		return n, errors.New("请检查 UUID、服务器地址和链接格式")
	}
	if _, ok := u.User.Password(); ok {
		return n, errors.New("UUID 后不能附加密码")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return n, errors.New("端口应为 1 到 65535")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return n, errors.New("链接参数编码无效")
	}
	for k, v := range q {
		if len(v) != 1 || !utf8.ValidString(v[0]) || strings.IndexFunc(v[0], unicode.IsControl) >= 0 {
			return n, errors.New("存在重复或无效参数")
		}
		switch k {
		case "type", "security", "encryption", "flow", "sni", "fp", "pbk", "sid", "spx", "path", "host", "serviceName", "mode", "headerType", "alpn", "allowInsecure", "insecure":
		default:
			return n, errors.New("含未支持的链接参数")
		}
	}
	get := q.Get
	for _, key := range []string{"allowInsecure", "insecure"} {
		switch get(key) {
		case "", "false", "0":
		default:
			return n, errors.New("不支持跳过证书验证")
		}
	}
	if get("encryption") != "" && get("encryption") != "none" || get("headerType") != "" && get("headerType") != "none" {
		return n, errors.New("仅支持 encryption=none 和 headerType=none")
	}
	id := u.User.Username()
	if len(id) == 32 {
		id = id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
	}
	n = Node{Name: u.Fragment, Type: "vless", Server: u.Hostname(), Port: port, UUID: id, UDP: true, Network: get("type"), Servername: get("sni"), Flow: get("flow"), Fingerprint: get("fp")}
	if n.Servername != "" && !hostOK(n.Servername) {
		return n, errors.New("SNI 主机名无效")
	}
	if get("alpn") != "" {
		n.ALPN = strings.Split(get("alpn"), ",")
	}
	switch get("security") {
	case "", "none":
		if n.Servername != "" {
			return n, errors.New("SNI 需要 TLS 或 Reality")
		}
	case "tls":
		n.TLS = true
	case "reality":
		n.TLS = true
		n.Reality = &RealityOptions{PublicKey: get("pbk"), ShortID: get("sid")}
		if n.Fingerprint == "" {
			n.Fingerprint = "chrome"
		}
		if get("spx") != "" && get("spx") != "/" {
			return n, errors.New("不支持自定义 Reality spx 路径")
		}
	default:
		return n, errors.New("仅支持 none、TLS 或 Reality")
	}
	if n.Reality == nil && (get("pbk") != "" || get("sid") != "" || get("spx") != "") {
		return n, errors.New("Reality 参数需要 security=reality")
	}
	if n.Network != "ws" && (get("host") != "" || get("path") != "" && get("path") != "/") {
		return n, errors.New("请检查 WebSocket 的 Host 和路径")
	}
	if n.Network != "grpc" && (get("serviceName") != "" || get("mode") != "") {
		return n, errors.New("服务名和模式仅适用于 gRPC")
	}
	switch n.Network {
	case "", "tcp", "raw":
		n.Network = "tcp"
	case "ws":
		n.WS = &WebSocketOptions{Path: get("path")}
		if n.WS.Path == "" {
			n.WS.Path = "/"
		}
		n.WS.Headers.Host = get("host")
		if len(n.WS.Path) > 2048 || !strings.HasPrefix(n.WS.Path, "/") || get("host") != "" && !hostOK(get("host")) {
			return n, errors.New("WebSocket 路径或 Host 无效")
		}
	case "grpc":
		if get("mode") != "" && get("mode") != "gun" || len(get("serviceName")) > 256 {
			return n, errors.New("gRPC 服务名无效或模式不支持")
		}
		n.GRPC = &GRPCOptions{Service: get("serviceName")}
	default:
		return n, errors.New("仅支持 TCP、WebSocket 和 gRPC 传输")
	}
	return n, n.validateVLESSOptions()
}

func (n Node) validateVLESSOptions() error {
	if n.Flow == "" && n.Reality == nil && n.Fingerprint == "" && len(n.ALPN) == 0 {
		return nil
	}
	if n.Type != "vless" || !n.TLS {
		return errors.New("这些扩展参数需要启用 VLESS TLS")
	}
	if n.Flow != "" && (n.Flow != "xtls-rprx-vision" || n.Network != "" && n.Network != "tcp") {
		return errors.New("仅支持 TCP 上的 xtls-rprx-vision")
	}
	switch n.Fingerprint {
	case "", "chrome", "firefox", "safari", "ios", "android", "edge", "360", "qq", "random", "randomized":
	default:
		return errors.New("不支持该客户端指纹")
	}
	if len(n.ALPN) > 4 {
		return Invalid
	}
	for _, v := range n.ALPN {
		if v != "h2" && v != "http/1.1" && v != "h3" {
			return errors.New("不支持该 ALPN 参数")
		}
	}
	if r := n.Reality; r != nil {
		key, e := base64.RawURLEncoding.DecodeString(r.PublicKey)
		_, e2 := hex.DecodeString(r.ShortID)
		if n.Servername == "" || len(key) != 32 || e != nil || len(r.ShortID) > 16 || e2 != nil {
			return errors.New("请检查 Reality 的 sni、pbk 和 sid")
		}
	}
	return nil
}
