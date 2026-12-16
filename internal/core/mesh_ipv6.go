package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const v6Conf = "/proc/sys/net/ipv6/conf/"
const v6Forward = v6Conf + "all/forwarding"

// Only recorded when we turn on global forwarding. Existing routers stay unmanaged.
type meshIPv6 struct {
	RestoreRA []string
}

func ipv6Plan() (*meshIPv6, error) {
	switch readTrim(v6Forward) {
	case "1":
		return nil, nil
	case "0":
	default:
		return nil, errors.New("系统不支持 IPv6 转发，可取消出口节点并单独发布子网")
	}
	entries, e := os.ReadDir(v6Conf)
	if e != nil {
		return nil, Offline
	}
	v := &meshIPv6{}
	for _, entry := range entries {
		name := entry.Name()
		if name == "all" || !entry.IsDir() {
			continue
		}
		// Changing conf/all/forwarding would replace divergent per-interface settings.
		if readTrim(v6Conf+name+"/forwarding") != "0" {
			return nil, errors.New("主机已配置独立 IPv6 转发策略，请先核对或仅发布子网")
		}
		if name == "lo" || name == "tailscale0" || name == "default" {
			continue
		}
		if readTrim(v6Conf+name+"/accept_ra") == "1" {
			v.RestoreRA = append(v.RestoreRA, name)
		}
	}
	return v, nil
}

func setForwardValue(path, from, to string) error {
	current := readTrim(path)
	if current == to {
		return nil
	}
	if current != from {
		return Conflict
	}
	if os.WriteFile(path, []byte(to), 0600) != nil || readTrim(path) != to {
		return errors.New("无法调整组网转发参数，请检查系统权限")
	}
	return nil
}

// Preserve kernel RA reception where enabled. Never enable it on a userspace-managed uplink.
func (v *meshIPv6) switchForwarding(enable bool) error {
	if !enable {
		if e := setForwardValue(v6Forward, "1", "0"); e != nil {
			return e
		}
	}
	for _, name := range v.RestoreRA {
		if filepath.Base(name) != name || name == "." || name == ".." || name == "" {
			return Conflict
		}
		path := v6Conf + name + "/accept_ra"
		if !enable && (!exists(path) || readTrim(path) != "2") {
			continue
		}
		from, to := "1", "2"
		if !enable {
			from, to = to, from
		}
		if e := setForwardValue(path, from, to); e != nil {
			return e
		}
	}
	if enable {
		return setForwardValue(v6Forward, "0", "1")
	}
	return nil
}

// Compare only the IPv6 gateway and device, ignoring expiring RA lifetimes.
func ipv6Defaults() ([]string, error) {
	b, e := Run(3, "ip", "-6", "-j", "route", "show", "default", "table", "main")
	var rows []route
	if e != nil || json.Unmarshal(b, &rows) != nil {
		return nil, Offline
	}
	var paths []string
	for _, r := range rows {
		paths = append(paths, r.Dev+" "+r.Gateway)
	}
	return paths, nil
}
