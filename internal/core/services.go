package core

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"time"

	"sort"
	"sync"
)

var unit = map[string]string{"mihomo": "560-gateway-mihomo.service", "tailscale": "tailscaled.service", "dns": networkService, "agent": "560-gateway-agent.service", "web": "560-gateway.service", "recovery": "560-gateway-recovery.service"}

func serviceLogs() (any, error) {
	args := []string{"-n", "160", "--no-pager", "-o", "json", "--output-fields=_SYSTEMD_UNIT,PRIORITY,SYSLOG_IDENTIFIER,MESSAGE_ID,UNIT"}
	for _, name := range unit {
		args = append(args, "-u", name)
	}
	b, e := Run(4, "journalctl", args...)
	if e != nil {
		return nil, e
	}
	entries := []Map{}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var row map[string]string
		if json.Unmarshal([]byte(line), &row) != nil {
			continue
		}
		for k, name := range unit {
			if row["_SYSTEMD_UNIT"] == name || row["UNIT"] == name {
				label := "服务事件"
				switch row["MESSAGE_ID"] {
				case "39f53479d3a045ac8e11786248231fbf":
					label = "启动成功"
				case "9d1aaa27d60140bd96365438aad20286":
					label = "已停止"
				case "be02cf6855d2428ba40df7e9d022f03d":
					label = "启动失败"
				default:
					if row["PRIORITY"] <= "3" {
						label = "服务异常"
					} else if row["PRIORITY"] == "4" {
						label = "警告"
					}
				}
				help := ""
				if row["PRIORITY"] != "" && row["PRIORITY"] <= "4" || label == "启动失败" {
					help = map[string]string{"dns": "检查 53 端口、绑定地址及上游可达性", "mihomo": "检查候选配置、监听端口和组件版本", "agent": "检查套接字权限与事务日志", "web": "检查管理端口、数据库权限与磁盘空间", "tailscale": "检查身份状态、TUN 与控制面连接", "recovery": "检查事务状态、自有规则与转发记录"}[k]
				}
				entries = append(entries, Map{"help": help, "unit": k, "event": label, "priority": row["PRIORITY"], "timestamp": row["__REALTIME_TIMESTAMP"]})
				break
			}
		}
	}
	return entries, nil
}
func versions() Map {
	b, _ := Run(3, Binary, "-v")
	t, _ := Run(3, "tailscale", "version")
	states := Map{}
	for k, v := range unit {
		x, _ := Run(2, "systemctl", "is-active", v)
		states[k] = strings.TrimSpace(string(x))
	}
	v := Map{"gateway": Version, "mihomo": strings.Split(string(b), "\n")[0], "tailscale": strings.Split(string(t), "\n")[0], "states": states}
	arch, _ := Run(2, "dpkg", "--print-architecture")
	v["architecture"] = strings.TrimSpace(string(arch))
	v["meshUpdate"] = exists("/etc/560-gateway/manage-mesh") && (exists("/usr/local/bin/tailscale") || exists("/etc/560-gateway/allow-apt-update"))
	return v
}
func (j *Journal) service(q Request) (any, error) {
	if active(j.Change.Status) || q.Expected != j.Revision {
		return nil, Conflict
	}
	name := unit[q.ID]
	if name == "" || q.ID != "tailscale" && q.ID != "mihomo" && q.ID != "dns" {
		return nil, Invalid
	}
	if q.ID == "tailscale" && !exists("/etc/560-gateway/manage-mesh") {
		return nil, errors.New("未授权管理组网客户端")
	}
	if q.Op == "component/restart" {
		if q.Confirm != "components/"+q.ID+"/restart" {
			return nil, Invalid
		}
		if q.ID == "mihomo" {
			if !j.Proxy.Enabled {
				return nil, Conflict
			}
			return true, j.start(j.Proxy)
		}
		if q.ID == "dns" && (!j.Network.Enabled || !j.Network.DNS) {
			return nil, Conflict
		}
		if _, e := Run(15, "systemctl", "restart", name); e != nil {
			return nil, e
		}
		if q.ID == "dns" {
			return true, probeDNS(j.Network)
		}
		st, e := (Tailscale{}).Status()
		if e != nil {
			return nil, e
		}
		return st.BackendState, nil
	}
	if q.Confirm != "components/"+q.ID+"/update" || q.ID == "dns" {
		return nil, Invalid
	}
	if !stableTag.MatchString(q.Digest) {
		return nil, Invalid
	}
	if q.ID == "tailscale" && !exists("/usr/local/bin/tailscale") && !exists("/etc/560-gateway/allow-apt-update") {
		return nil, errors.New("未授权管理 APT 安装的 Tailscale")
	}
	path := "/run/560-gateway/update-" + q.ID
	if err := Atomic(path, []byte(q.Digest)); err != nil {
		return nil, err
	}
	if _, err := Run(6, "systemctl", "start", "--no-block", "560-gateway-update@"+q.ID+".service"); err != nil {
		os.Remove(path)
		return nil, errors.New("无法启动官方更新任务")
	}
	return true, nil
}

var stableTag = regexp.MustCompile(`^v[0-9]{1,9}\.[0-9]{1,9}\.[0-9]{1,9}$`)

// Downloads run in a separate systemd unit. Keep the journal available to
// status and recovery while the unit verifies and installs the release.
func waitUpdate(q Request) (any, error) {
	unitName := "560-gateway-update@" + q.ID + ".service"
	deadline := time.Now().Add(320 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(time.Second)
		state, _ := Run(3, "systemctl", "is-active", unitName)
		switch strings.TrimSpace(string(state)) {
		case "activating", "active", "deactivating":
			continue
		case "inactive", "failed":
			os.Remove("/run/560-gateway/update-" + q.ID)
			if strings.TrimSpace(string(state)) == "inactive" {
				return versions(), nil
			}
			return nil, errors.New("官方更新失败，请检查组件维护日志、下载及兼容性")
		}
	}
	return nil, errors.New("更新超时，请核对组件状态")
}

type Timing struct {
	GoogleTLS *TLSReport `json:",omitempty"`
	QUIC              string `json:",omitempty"`
	Name              string
	Delay             int
	FirstMS, SecondMS int
}

func batch(q Request, p Settings, secret string) (any, error) {
	if len(q.Settings.Devices) < 1 || len(q.Settings.Devices) > 20 || !p.Enabled {
		return nil, Invalid
	}
	profile, err := Parse(p.YAML)
	if err != nil || secret == "" {
		return nil, Invalid
	}
	entries := make(map[string]Settings, len(profile.Proxies))
	udp := make(map[string]bool)
	for i, node := range profile.Proxies {
		udp[node.Name] = node.UDP
		entries[node.Name] = delayEntry(p.controllerPort(), i, node.Name, secret)
	}
	for _, name := range q.Settings.Devices {
		if _, ok := entries[name]; !ok {
			return nil, Invalid
		}
	}
	out := make([]Timing, len(q.Settings.Devices))
	var wg sync.WaitGroup
	parallel := 3
	if Lightweight() {
		parallel = 2
	}
	sem := make(chan struct{}, parallel)
	for n, name := range q.Settings.Devices {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { wg.Done(); <-sem }()
			out[n] = nodeTiming(name, entries[name])
			if q.Settings.ProbeQUIC {
				out[n].QUIC = "unsupported"
				if udp[name] {
					out[n].QUIC = probeQUIC(entries[name])
				}
			}
		}()
	}
	wg.Wait()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Delay > 0 && (out[j].Delay == 0 || out[i].Delay < out[j].Delay) })
	return out, nil
}
