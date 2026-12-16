package core

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
)

const liteMarker = "/run/560-gateway/lightweight"

type Hardware struct {
	Model, System, Kernel, Arch string
	OneCloud, Armbian           bool
	MemoryMiB                   int
}

func field(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.Trim(v, " \"'")
		}
	}
	return ""
}
func identify(model, compatible, board, release, mem string) Hardware {
	h := Hardware{Model: strings.Trim(model, "\x00 \n"), System: field(release, "PRETTY_NAME"), Armbian: board != "", Arch: runtime.GOARCH}
	if h.Arch == "arm" {
		h.Arch = "armhf"
	}
	if h.Model == "" {
		h.Model = field(board, "BOARD_NAME")
	}
	if h.Model == "" {
		h.Model = readTrim("/sys/class/dmi/id/product_name")
	}
	if h.Armbian && !strings.HasPrefix(h.System, "Armbian") {
		h.System = "Armbian " + field(board, "VERSION") + " · " + h.System
	}
	var kb int64
	fmt.Sscanf(mem, "MemTotal: %d", &kb)
	h.MemoryMiB = int(kb / 1024)
	id := strings.ToLower(h.Model + " " + compatible + " " + field(board, "BOARD"))
	h.OneCloud = strings.Contains(id, "onecloud") || strings.Contains(id, "one cloud") || strings.Contains(id, "玩客云")
	return h
}

var hardware = sync.OnceValue(func() Hardware {
	h := identify(readTrim("/proc/device-tree/model"), readTrim("/proc/device-tree/compatible"), readTrim("/etc/armbian-release"), readTrim("/etc/os-release"), readTrim("/proc/meminfo"))
	h.Kernel = readTrim("/proc/sys/kernel/osrelease")
	return h
})

func (h Hardware) lite(mode string) bool {
	if mode == "light" {
		return true
	}
	if mode == "standard" {
		return false
	}
	return h.OneCloud || h.MemoryMiB > 0 && h.MemoryMiB <= 1024
}
func Lightweight() bool { return exists(liteMarker) }
func syncLight(mode string) error {
	if hardware().lite(mode) {
		if Lightweight() {
			return nil
		}
		return Atomic(liteMarker, []byte("1\n"))
	}
	if e := os.Remove(liteMarker); e != nil && !os.IsNotExist(e) {
		return e
	}
	return nil
}
func (j *Journal) applyPerformance(mode string) error {
	if e := syncLight(mode); e != nil {
		return e
	}
	if j.Proxy.Enabled {
		if e := j.start(j.Proxy); e != nil {
			return e
		}
	}
	if j.Network.Enabled && j.Network.DNS {
		return j.transition(j.Network, j.Network, nil)
	}
	return nil
}
func recommended(tproxy, tun, routes bool) string {
	if routes && tproxy {
		return "tproxy"
	}
	if routes && tun {
		return "tun"
	}
	return "explicit"
}

var lastHardware struct {
	at     time.Time
	result Map
}

func hardwareInfo() Map {
	// Called under the agent journal lock. Avoid repeating kernel probes on each UI refresh.
	if time.Since(lastHardware.at) < time.Minute {
		return lastHardware.result
	}
	_, e := ipJSON("rule", "show")
	routes := e == nil && pipeline("nft", "table inet gwtest"+Token()[:10]+" {\nchain check { type filter hook prerouting priority mangle; policy accept;\n ct state new meta mark set 1\n}\n}\n", "-c", "-f", "-") == nil
	tun := exists("/dev/net/tun") && exists("/usr/lib/560-gateway/gateway-dial")
	tproxy := socketCapability() && tproxyProbe()
	lastHardware.result = Map{"device": hardware(), "tun": tun, "tproxy": tproxy, "routing": routes, "suggest": recommended(tproxy, tun, routes)}
	lastHardware.at = time.Now()
	return lastHardware.result
}
