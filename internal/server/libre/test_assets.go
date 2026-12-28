//go:build wiptest

package libre

import "embed"

// The CLI tests link a new server binary with a unique socket name per test.
// Exercise the full payload separately in TestOfflineRelease.
//
//go:embed assets/translate.py
var resources embed.FS
