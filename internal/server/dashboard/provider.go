package dashboard

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const (
	localProvider  = "LibreTranslate"
	googleProvider = "Google Translate"
)

// password.Load has already checked that the configuration directory is
// controlled by its owner. Only an unambiguous owner setting opts into Google.
// An invalid configuration disables translation without hiding the original.
func translationProvider() string {
	root, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(root, "wip", "config.json")
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrNotExist) {
		return localProvider
	}
	if err != nil {
		return ""
	}
	file := os.NewFile(uintptr(fd), path)
	defer file.Close()
	var stat unix.Stat_t
	if unix.Fstat(fd, &stat) != nil || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Mode&0022 != 0 || stat.Uid != uint32(os.Geteuid()) {
		return ""
	}
	const maxConfig = 16 << 10
	data, err := io.ReadAll(io.LimitReader(file, maxConfig+1))
	if err != nil || len(data) > maxConfig || !json.Valid(data) {
		return ""
	}
	// Reject duplicate keys, including contradictory provider choices.
	dec := json.NewDecoder(bytes.NewReader(data))
	if token, _ := dec.Token(); token != json.Delim('{') {
		return ""
	}
	provider := localProvider
	seen := false
	for dec.More() {
		key, _ := dec.Token()
		if key != "translation_provider" {
			if err := dec.Decode(new(json.RawMessage)); err != nil {
				return ""
			}
			continue
		}
		if seen {
			return ""
		}
		seen = true
		choice, _ := dec.Token()
		switch choice {
		case "libretranslate":
		case "google":
			provider = googleProvider
		default:
			return ""
		}
	}
	return provider
}
