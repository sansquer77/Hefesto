package server

// localHealth builds authenticated health metadata entirely from the local
// build. Legacy update settings must never trigger a release lookup.
func localHealth(version string) map[string]any {
	return map[string]any{"ok": true, "service": "hefesto", "version": version}
}
