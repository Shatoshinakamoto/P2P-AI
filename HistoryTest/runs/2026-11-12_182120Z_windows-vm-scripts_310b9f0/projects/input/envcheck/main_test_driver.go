//go:build linux || windows

package main

// main_test_driver.go -- scratch driver for HistoryTest: parses the runner.env that config.ps1 wrote with the
// runner's own parser (cmd/p2psandbox/envfile.go, copied next to this file by ps_checks.sh) and prints the keys.
import (
	"fmt"
	"os"
)

type cfgError struct{ msg string }

func (e cfgError) Error() string { return e.msg }

func main() {
	kv, err := readEnvFile(os.Args[1])
	if err != nil {
		fmt.Println("envfile: refused:", err)
		os.Exit(1)
	}
	for _, p := range kv {
		fmt.Println("envfile key:", p[0])
	}
	fmt.Printf("envfile: %d settings accepted\n", len(kv))
}
