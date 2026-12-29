//go:build wiptest

package bootstrap

import (
	"fmt"
	"os"
	"regexp"
)

// A fresh linker marker lets the test harness verify the hook before it
// executes any binary. Never fall back to the installed server's socket.
var testBuildID string
var ownerName = os.Getenv("WIP_TEST_SCOPE")

func init() {
	if testBuildID == "" || !regexp.MustCompile(`^@wip\.test\.[A-Z2-7]{26}$`).MatchString(ownerName) {
		fmt.Fprintln(os.Stderr, "invalid test ownership scope")
		os.Exit(1)
	}
}
