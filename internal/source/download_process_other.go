//go:build !darwin && !linux

package source

import "os/exec"

func cancelDownloadProcessTree(*exec.Cmd) {}
