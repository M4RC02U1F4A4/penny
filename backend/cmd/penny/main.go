// Command penny serves the JSON API of Penny and, when PENNY_STATIC_DIR is
// set, the built frontend next to it.
//
// Exit codes: 0 after a clean stop, 1 on a runtime failure, 2 on a
// configuration error.
package main

import (
	"fmt"
	"os"

	"github.com/M4RC02U1F4A4/penny/backend/internal/config"
)

// version is set at build time (-ldflags "-X main.version=...").
var version = "dev"

const (
	exitRuntime = 1
	exitConfig  = 2
)

func main() {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "configuration:", err)
		os.Exit(exitConfig)
	}
	_ = cfg
	_ = exitRuntime
}
