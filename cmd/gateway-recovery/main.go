package main

import (
	"gateway560/internal/core"
	"log"
	"os"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "safe-mode" {
		if e := core.Recover(false, true); e != nil {
			log.Fatal(e)
		}
		return
	}
	log.Fatal(core.Watch())
}
