package bootstrap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/adrg/xdg"
)

type record struct {
	Endpoint   string `json:"endpoint"`
	Credential string `json:"credential"`
}

func fingerprint(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func private(info os.FileInfo) bool {
	return info.Mode().Perm()&0077 == 0 && info.Sys().(*syscall.Stat_t).Uid == uint32(os.Geteuid())
}

func runtimePath() (string, error) {
	if !filepath.IsAbs(xdg.RuntimeDir) {
		return "", errors.New("expected an absolute runtime directory")
	}
	dir := filepath.Join(xdg.RuntimeDir, "wip")
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || !private(info) {
		return "", errors.New("expected a private wip runtime directory")
	}
	return filepath.Join(dir, "server.json"), nil
}

func publish(current record) (string, error) {
	if !filepath.IsAbs(xdg.RuntimeDir) {
		return "", errors.New("expected an absolute runtime directory")
	}
	if err := os.MkdirAll(filepath.Join(xdg.RuntimeDir, "wip"), 0700); err != nil {
		return "", err
	}
	path, err := runtimePath()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(current)
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp(filepath.Dir(path), "server-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return "", err
	}
	return fingerprint(data), nil
}

func discover(expected string) (record, error) {
	path, err := runtimePath()
	if err != nil {
		return record{}, err
	}
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return record{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || !private(info) {
		return record{}, errors.New("unsafe server record")
	}
	data, err := io.ReadAll(io.LimitReader(file, 4097))
	var current record
	if err != nil || len(data) > 4096 || fingerprint(data) != expected || json.Unmarshal(data, &current) != nil || current.Credential == "" {
		return record{}, errors.New("invalid server record")
	}
	address := strings.TrimSuffix(strings.TrimPrefix(current.Endpoint, "http://"), "/rpc")
	addr, err := netip.ParseAddrPort(address)
	if err != nil || addr.Addr() != netip.MustParseAddr("127.0.0.1") || addr.Port() == 0 || current.Endpoint != "http://"+addr.String()+"/rpc" {
		return record{}, errors.New("invalid RPC endpoint")
	}
	return current, nil
}

func removeRecord(id string) {
	if _, err := discover(id); err != nil {
		return
	}
	if path, err := runtimePath(); err == nil {
		os.Remove(path)
	}
}
