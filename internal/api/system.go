package api

import (
	"encoding/json"
	"fmt"
	"gateway560/internal/core"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

func read(file string) string { b, _ := os.ReadFile(file); return strings.TrimSpace(string(b)) }
func status() core.Map {
	var up float64
	fmt.Sscan(read("/proc/uptime"), &up)
	host, _ := os.Hostname()
	var total, avail, rx, tx, user, nice, sys, idle, wait, irq, soft, steal uint64
	fmt.Sscanf(read("/proc/stat"), "cpu %d %d %d %d %d %d %d %d", &user, &nice, &sys, &idle, &wait, &irq, &soft, &steal)
	for _, l := range strings.Split(read("/proc/meminfo"), "\n") {
		if strings.HasPrefix(l, "MemTotal:") {
			fmt.Sscanf(l, "MemTotal: %d", &total)
		}
		if strings.HasPrefix(l, "MemAvailable:") {
			fmt.Sscanf(l, "MemAvailable: %d", &avail)
		}
	}
	var disk syscall.Statfs_t
	syscall.Statfs("/", &disk)
	var ints []core.Map
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		var ips []string
		for _, a := range as {
			ips = append(ips, a.String())
		}
		var x, y uint64
		fmt.Sscan(read("/sys/class/net/"+i.Name+"/statistics/rx_bytes"), &x)
		fmt.Sscan(read("/sys/class/net/"+i.Name+"/statistics/tx_bytes"), &y)
		rx += x
		tx += y
		var rxErr, txErr uint64
		fmt.Sscan(read("/sys/class/net/"+i.Name+"/statistics/rx_errors"), &rxErr)
		fmt.Sscan(read("/sys/class/net/"+i.Name+"/statistics/tx_errors"), &txErr)
		ints = append(ints, core.Map{"rx": x, "tx": y, "errors": rxErr + txErr, "forward": read("/proc/sys/net/ipv4/conf/"+i.Name+"/forwarding") == "1", "name": i.Name, "ips": ips, "up": i.Flags&net.FlagUp != 0, "mac": i.HardwareAddr.String()})
	}
	_, e := os.Stat("/dev/net/tun")
	var temp any
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*/temp")
	for _, z := range zones {
		var n int
		if _, err := fmt.Sscan(read(z), &n); err == nil && n > 0 && n < 180000 {
			temp = float64(n) / 1000
			break
		}
	}
	load := strings.Fields(read("/proc/loadavg"))
	if len(load) > 3 {
		load = load[:3]
	}
	return core.Map{"load": load, "temperature": temp, "host": host, "version": core.Version, "arch": runtime.GOARCH, "cores": runtime.NumCPU(), "kernel": read("/proc/sys/kernel/osrelease"), "uptime": int(up), "total": total, "avail": avail, "blockSize": disk.Bsize, "disk": disk.Blocks, "free": disk.Bavail, "ticks": user + nice + sys + idle + wait + irq + soft + steal, "idle": idle + wait, "rx": rx, "tx": tx, "time": time.Now().UnixMilli(), "interfaces": ints, "tun": e == nil, "forward": read("/proc/sys/net/ipv4/ip_forward") == "1"}
}
func network() core.Map {
	m := status()
	for k, args := range map[string][]string{"neighbors": {"-j", "neigh"}, "routes": {"-j", "route"}, "rules": {"-j", "rule"}} {
		var v any
		b, e := core.Run(2, "ip", args...)
		if e == nil && json.Unmarshal(b, &v) == nil {
			m[k] = v
		}
	}
	return m
}
