package tools

// CrispASRIsLegacy reports whether lookups currently resolve to the
// CPU-compatible Windows CrispASR build, including after a runtime
// SwitchToLegacyCrispASR. It only reads manager memory.
func (m *Manager) CrispASRIsLegacy() bool {
	if m == nil {
		return false
	}
	a, ok := m.asset(CrispASR)
	return ok && a.Dir == crispASRWindowsAsset(true).Dir
}
