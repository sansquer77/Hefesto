package server

import (
	"reflect"
	"testing"
)

func TestLocalHealthIgnoresLegacyUpdateSettings(t *testing.T) {
	want := map[string]any{"ok": true, "service": "hefesto", "version": "1.0.0"}
	for _, value := range []string{"", "1", "true", "on", "yes"} {
		t.Setenv("HEFESTO_UPDATE_CHECK", value)
		if got := localHealth("1.0.0"); !reflect.DeepEqual(got, want) {
			t.Fatalf("legacy setting %q returned %v, want %v", value, got, want)
		}
	}
}
