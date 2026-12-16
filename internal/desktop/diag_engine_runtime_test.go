package desktop

import (
	"runtime"
	"testing"

	"earloop/internal/tools"
)

func TestDiagSnapshotEngineFactFollowsCrispASRSwitch(t *testing.T) {
	a := diagHookTestApp(t)
	a.tools = &tools.Manager{
		Dir: t.TempDir(),
		Assets: map[string]tools.Asset{
			tools.CrispASR: {
				Archive: tools.Zip,
				Whole:   true,
				Dir:     "crispasr-v0.8.54",
				Entry:   "crispasr-windows-x86_64-cpu/crispasr.exe",
			},
		},
	}
	if got := a.diagSnapshotEngineFactFor("windows"); got != "转写引擎：标准引擎" {
		t.Fatalf("before switch = %q", got)
	}
	if !a.toolbox().SwitchToLegacyCrispASR() {
		t.Fatal("standard Windows asset did not switch to legacy")
	}
	if got := a.diagSnapshotEngineFactFor("windows"); got != "转写引擎：兼容引擎" {
		t.Fatalf("after switch = %q", got)
	}
}

func TestDiagSnapshotEngineFactLeavesToolboxOnOtherOS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("non-Windows check")
	}
	a := diagHookTestApp(t)
	if got := a.diagSnapshotEngineFact(); got != "" {
		t.Fatalf("engine fact = %q, want empty", got)
	}
	lines := a.diagSnapshot()
	for _, line := range lines {
		if line == "转写引擎：标准引擎" || line == "转写引擎：兼容引擎" {
			t.Fatalf("non-Windows snapshot included engine fact: %v", lines)
		}
	}
	if a.tools != nil {
		t.Fatal("non-Windows snapshot touched the toolbox")
	}
}
