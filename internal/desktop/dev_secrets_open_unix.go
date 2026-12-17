//go:build darwin || linux || freebsd || openbsd || netbsd || dragonfly || solaris || illumos || aix

package desktop

import (
	"os"

	"golang.org/x/sys/unix"
)

func openSecretNoFollow(name string) (*os.File, error) {
	return os.OpenFile(name, os.O_RDONLY|unix.O_NOFOLLOW, 0)
}
