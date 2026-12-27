package dashboard

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/adrg/xdg"
)

func loadPassword() (*[sha256.Size]byte, error) {
	if root := os.Getenv("XDG_CONFIG_HOME"); root != "" && !filepath.IsAbs(root) {
		return nil, errors.New("expected absolute XDG_CONFIG_HOME")
	}
	if !filepath.IsAbs(xdg.ConfigHome) {
		return nil, errors.New("expected absolute XDG_CONFIG_HOME")
	}
	path := filepath.Join(xdg.ConfigHome, "wip", "dashboard-password")
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, errors.New("expected a private regular file owned by the server user")
	}
	const limit = 4096
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	line, newline := strings.CutSuffix(string(data), "\n")
	if newline {
		line = strings.TrimSuffix(line, "\r")
	}
	if len(data) > limit || !utf8.ValidString(line) || strings.TrimSpace(line) == "" || strings.IndexFunc(line, unicode.IsControl) >= 0 {
		return nil, errors.New("expected one nonblank UTF-8 line without controls, at most 4096 bytes")
	}
	hash := sha256.Sum256([]byte(line))
	return &hash, nil
}

func (d *Dashboard) local(r *http.Request) bool {
	if r.Host != d.host {
		return false
	}
	for _, origin := range r.Header.Values("Origin") {
		if origin != "http://"+d.host {
			return false
		}
	}
	for _, site := range r.Header.Values("Sec-Fetch-Site") {
		if site != "none" && site != "same-origin" {
			return false
		}
	}
	for _, dest := range r.Header.Values("Sec-Fetch-Dest") {
		if dest == "frame" || dest == "iframe" || dest == "embed" || dest == "object" {
			return false
		}
	}
	return true
}

func (d *Dashboard) authorized(r *http.Request) bool {
	if d.password == nil {
		return true
	}
	user, password, ok := r.BasicAuth()
	hash := sha256.Sum256([]byte(password))
	return ok && user == "wip" && subtle.ConstantTimeCompare(hash[:], d.password[:]) == 1
}
