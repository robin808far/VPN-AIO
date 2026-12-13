//go:build linux

package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func lockState(dir, name string) (io.Closer, error) {
	fd, err := syscall.Open(filepath.Join(dir, name), syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	var stat syscall.Stat_t
	if err = syscall.Fstat(fd, &stat); err == nil && (stat.Mode&syscall.S_IFMT != syscall.S_IFREG || stat.Mode&0077 != 0 || stat.Nlink != 1 || stat.Uid != uint32(os.Geteuid())) {
		err = errors.New("state lock must be an owned private regular file")
	}
	if err == nil {
		err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			err = ErrOwned
		}
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	// Close releases the lock. Never unlink: another opener must see this inode.
	return f, nil
}
