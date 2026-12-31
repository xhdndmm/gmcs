//go:build windows

package world

import "os"

func openReadNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
