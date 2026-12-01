package desktop

import "golang.org/x/sys/unix"

func errorLogOSVersion() string {
	version, _ := unix.Sysctl("kern.osproductversion")
	return version
}
