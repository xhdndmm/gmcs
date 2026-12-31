//go:build windows

package server

import "os"

func openReadNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
