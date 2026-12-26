//go:build !windows && !darwin

package netx

func loadSystemProxy() systemProxyConfig {
	return systemProxyConfig{}
}
