package subprocess

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestToolCommandRunsWithoutConsoleAndCapturesOutput(t *testing.T) {
	cmd := CommandContext(t.Context(), "cmd.exe", "/d", "/c", "echo tool output")
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatal("tool command can open a console window")
	}
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "tool output" {
		t.Fatalf("tool output = %q, error = %v", out, err)
	}
}
