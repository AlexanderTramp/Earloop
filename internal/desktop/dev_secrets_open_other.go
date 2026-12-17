//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd && !dragonfly && !solaris && !illumos && !aix

package desktop

import (
	"os"
)

func openSecretNoFollow(name string) (*os.File, error) {
	return nil, errDevSecretsUnsupported
}
