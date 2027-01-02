//go:build !windows

package logging

import (
	"os"
	"syscall"
)

func openAppendNoFollow(path string, perm os.FileMode) (*os.File, error) {
	if path == "" {
		return nil, os.ErrInvalid
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, perm)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}
