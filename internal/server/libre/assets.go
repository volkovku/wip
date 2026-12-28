//go:build !wiptest

package libre

import "embed"

//go:embed assets
var resources embed.FS
