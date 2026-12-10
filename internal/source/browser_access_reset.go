package source

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// bundleID is the identifier macOS keys Earloop's grants by. It is the
// identifier in mygo.json.
const bundleID = "app.earloop"

// A grant to read another app's data is bound to the code that received it.
// An ad hoc signature is the hash of one build, so a build made after the
// grant no longer matches it: macOS records a denial and the switch in System
// Settings turns itself off, however often it is turned on again. Clearing
// the stale grants lets the running build get its own.
var (
	appDataServices = []string{"SystemPolicyAppDataDetailed", "SystemPolicyAppData"}
	fullDiskService = []string{"SystemPolicyAllFiles"}
)

// resetService clears the grants of this app for one tccutil service. Tests
// replace it: the real one changes system permissions.
var resetService = func(ctx context.Context, service string) error {
	out, err := exec.CommandContext(ctx, "/usr/bin/tccutil", "reset", service, bundleID).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ResetBrowserAccess clears the grants macOS holds for this app to read the
// data of browser, then looks at the browser's data once, so that macOS
// records the running build in System Settings, where the learner can allow
// it. Only this app's own grants are cleared.
func ResetBrowserAccess(ctx context.Context, browser string) error {
	if runtime.GOOS != "darwin" {
		return errors.New("只有 macOS 需要重置授权")
	}
	services := appDataServices
	if strings.EqualFold(browser, "safari") {
		services = fullDiskService
	}
	var first error
	cleared := false
	for _, service := range services {
		if err := resetService(ctx, service); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		cleared = true
	}
	if !cleared {
		return first
	}
	cookieAccessDenied(browser)
	return nil
}
