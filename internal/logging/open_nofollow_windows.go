//go:build windows

package logging

import (
	"errors"
	"os"
)

func openAppendNoFollow(path string, perm os.FileMode) (*os.File, error) {
	if path == "" {
		return nil, os.ErrInvalid
	}
	linfo, err := os.Lstat(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		f, createErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, perm)
		if createErr != nil {
			return nil, createErr
		}
		finfo, statErr := f.Stat()
		if statErr != nil {
			_ = f.Close()
			return nil, statErr
		}
		if !finfo.Mode().IsRegular() {
			_ = f.Close()
			return nil, os.ErrInvalid
		}
		return f, nil
	}
	if linfo.Mode()&os.ModeSymlink != 0 || !linfo.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, perm)
	if err != nil {
		return nil, err
	}
	finfo, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !finfo.Mode().IsRegular() || !os.SameFile(linfo, finfo) {
		_ = f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}
