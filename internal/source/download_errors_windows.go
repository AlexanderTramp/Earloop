//go:build windows

package source

func isDownloadQuota(error) bool { return false }
