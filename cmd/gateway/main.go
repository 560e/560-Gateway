package main

import (
	"bufio"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"gateway560/internal/api"
	"gateway560/internal/core"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"syscall"
)

//go:embed all:ui
var files embed.FS

func main() {
	syscall.Umask(0077)
	if len(os.Args) < 2 {
		log.Fatal("serve | version | status | doctor | plan | apply | confirm | rollback | safe-mode | backup | restore | uninstall")
	}
	op := os.Args[1]
	switch op {
	case "terminal-admin":
		if len(os.Args) != 3 {
			log.Fatal("需要操作类型")
		}
		value := ""
		if os.Args[2] != "show" {
			sc := bufio.NewScanner(os.Stdin)
			if !sc.Scan() {
				log.Fatal("未读取到输入")
			}
			value = sc.Text()
		}
		msg, err := api.TerminalAdmin(os.Args[2], value)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(msg)
		return
	case "serve":
		f := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := f.String("listen", "127.0.0.1:56080", "address")
		dir := f.String("data", core.Web, "state")
		cert := f.String("cert", "", "TLS certificate")
		key := f.String("key", "", "TLS key")
		f.Parse(os.Args[2:])
		ui, _ := fs.Sub(files, "ui")
		log.Fatal(api.Listen(*addr, *dir, http.FileServer(http.FS(ui)), *cert, *key))
	case "version":
		fmt.Println(core.Version)
		return
	case "safe-mode":
		if e := core.Recover(false, true); e != nil {
			log.Fatal(e)
		}
		return
	case "uninstall":
		log.Fatal(syscall.Exec("/usr/lib/560-gateway/uninstall.sh", os.Args[1:], []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}))
	case "doctor":
		op = "components"
	case "status", "backup":
	case "plan", "apply", "confirm", "rollback", "restore":
	default:
		log.Fatal("未知命令")
	}
	var q core.Request
	if op == "plan" || op == "apply" || op == "confirm" || op == "rollback" || op == "restore" {
		d := json.NewDecoder(io.LimitReader(os.Stdin, 2<<20))
		d.DisallowUnknownFields()
		if op == "restore" {
			var b api.Input
			if d.Decode(&b) != nil || !api.ValidLegacyBackup(b.Backup, b.Checksum) {
				log.Fatal(core.Invalid)
			}
			q.Settings = b.Backup.Settings
			q.Expected = b.Expected
			op = "plan"
		} else if d.Decode(&q) != nil {
			log.Fatal(core.Invalid)
		}
	}
	if op == "backup" {
		q.Op = "status"
	} else {
		q.Op = op
	}
	data, e := core.Call(q)
	if e != nil {
		log.Fatal(e)
	}
	if op == "backup" {
		var v struct {
			Proxy    struct{ Settings core.Settings }
			Revision int
		}
		if json.Unmarshal(core.JSON(data), &v) != nil {
			log.Fatal(core.Invalid)
		}
		host, _ := os.Hostname()
		b := api.Backup{Version: 1, Host: host, Settings: v.Proxy.Settings}
		data = core.Map{"Backup": b, "Checksum": core.Hash(core.JSON(b)), "expected_revision": v.Revision}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(data)
}
