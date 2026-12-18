package desktop

import (
	"runtime/debug"

	"github.com/egoist/mygo"
)

// fallbackAppVersion mirrors the version in mygo.json. Packaged builds get
// their version from the bundle that `mygo build` stamps; source and test
// builds use this constant instead. TestFallbackAppVersionMatchesManifest
// keeps the two in sync.
const fallbackAppVersion = "1.1.30"

// appVersion returns the version of the running app, so the about page, update
// check and logs agree with the installed bundle.
func appVersion() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return fallbackAppVersion
}

// mygoVersion returns the version of the MyGo framework the app was built
// with, for the about page.
func mygoVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/egoist/mygo" {
				return dep.Version
			}
		}
	}
	return "未知"
}
