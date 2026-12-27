package password

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
	"golang.org/x/sys/unix"
)

const name = "dashboard-password"

var (
	unsafeDir  = errors.New("expected an owner-controlled wip configuration directory")
	unsafeFile = errors.New("expected a private regular dashboard-password file owned by the current user")
)

func directory(create bool) (*os.File, error) {
	root := xdg.ConfigHome
	if raw := os.Getenv("XDG_CONFIG_HOME"); raw != "" {
		root = raw
	}
	if !filepath.IsAbs(root) {
		return nil, errors.New("expected absolute XDG_CONFIG_HOME")
	}
	path := filepath.Join(root, "wip")
	if create && os.MkdirAll(path, 0700) != nil {
		return nil, unsafeDir
	}
	fd, err := unix.Open(path, unix.O_PATH|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) && !create {
		return nil, nil
	}
	if err != nil {
		return nil, unsafeDir
	}
	dir := os.NewFile(uintptr(fd), path)
	var stat unix.Stat_t
	if unix.Fstat(fd, &stat) != nil || stat.Uid != uint32(os.Geteuid()) || stat.Mode&0022 != 0 {
		dir.Close()
		return nil, unsafeDir
	}
	return dir, nil
}

func exists(dir *os.File) (bool, error) {
	var stat unix.Stat_t
	err := unix.Fstatat(int(dir.Fd()), name, &stat, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, unix.ENOENT) {
		return false, nil
	}
	if err != nil || !private(stat) {
		return false, unsafeFile
	}
	return true, nil
}

func private(stat unix.Stat_t) bool {
	return stat.Mode&unix.S_IFMT == unix.S_IFREG && stat.Mode&0077 == 0 && stat.Uid == uint32(os.Geteuid())
}

// Load returns nil for an unprotected dashboard.
func Load() (*Verifier, error) {
	dir, err := directory(false)
	if dir == nil {
		return nil, err
	}
	defer dir.Close()
	if ok, err := exists(dir); !ok {
		return nil, err
	}
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, unsafeFile
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	var stat unix.Stat_t
	if unix.Fstat(fd, &stat) != nil || !private(stat) {
		return nil, unsafeFile
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(recordSize+1)))
	if err != nil {
		return nil, errors.New("cannot read dashboard-password")
	}
	return parse(string(data))
}

func save(record string) error {
	dir, err := directory(true)
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := exists(dir); err != nil {
		return err
	}
	parent := int(dir.Fd())
	temp := ".dashboard-password-" + rand.Text()
	fd, err := unix.Openat(parent, temp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0600)
	if err != nil {
		return errors.New("cannot create dashboard-password")
	}
	defer unix.Unlinkat(parent, temp, 0)
	file := os.NewFile(uintptr(fd), temp)
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return errors.New("cannot secure dashboard-password")
	}
	_, err = file.WriteString(record)
	closeErr := file.Close()
	if err != nil || closeErr != nil || unix.Renameat(parent, temp, parent, name) != nil {
		return errors.New("cannot save dashboard-password")
	}
	return nil
}

// Clear removes a private password file even when its contents are invalid.
func Clear() error {
	dir, err := directory(false)
	if dir == nil {
		return err
	}
	defer dir.Close()
	if ok, err := exists(dir); !ok {
		return err
	}
	if err := unix.Unlinkat(int(dir.Fd()), name, 0); err != nil && !errors.Is(err, unix.ENOENT) {
		return errors.New("cannot remove dashboard-password")
	}
	return nil
}
