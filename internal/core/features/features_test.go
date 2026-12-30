package features

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestFeatureKeysUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range All {
		if f.Key == "" || f.Label == "" {
			t.Errorf("feature with empty key or label: %+v", f)
		}
		if seen[f.Key] {
			t.Errorf("duplicate feature key %q", f.Key)
		}
		seen[f.Key] = true
		for _, p := range []string{f.OperatorDef, f.ViewerDef} {
			if p != PermManage && p != PermRead && p != PermNone {
				t.Errorf("feature %q has invalid default permission %q", f.Key, p)
			}
		}
	}
}

// The frontend App Services catalog must not reference a feature the backend
// does not know; otherwise its permission can never be granted from Settings.
func TestAppServicesCatalogMatchesRegistry(t *testing.T) {
	raw, err := os.ReadFile("../../../web/src/lib/appServices.ts")
	if err != nil {
		t.Skipf("frontend catalog not available: %v", err)
	}
	re := regexp.MustCompile(`feature:\s*'([a-z0-9_]+)'`)
	matches := re.FindAllStringSubmatch(string(raw), -1)
	if len(matches) == 0 {
		t.Fatal("no feature entries parsed from appServices.ts")
	}
	for _, m := range matches {
		if !Exists(m[1]) {
			t.Errorf("appServices.ts feature %q is missing from internal/core/features", m[1])
		}
	}
}

// SettingsView must offer every registry feature, otherwise a module can never
// be granted from the role editor.
func TestSettingsExposesEveryFeature(t *testing.T) {
	raw, err := os.ReadFile("../../../web/src/views/SettingsView.vue")
	if err != nil {
		t.Skipf("SettingsView not available: %v", err)
	}
	content := string(raw)
	start := strings.Index(content, "const SYSTEM_FEATURES = [")
	if start < 0 {
		t.Fatal("SYSTEM_FEATURES block not found in SettingsView.vue")
	}
	end := strings.Index(content[start:], "\n];")
	if end < 0 {
		t.Fatal("SYSTEM_FEATURES block is not terminated")
	}
	block := content[start : start+end]
	re := regexp.MustCompile(`key:\s*'([a-z0-9_]+)'`)
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(block, -1) {
		seen[m[1]] = true
	}
	for _, f := range All {
		if !seen[f.Key] {
			t.Errorf("SettingsView SYSTEM_FEATURES is missing %q", f.Key)
		}
	}
	for key := range seen {
		if !Exists(key) {
			t.Errorf("SettingsView SYSTEM_FEATURES has unknown feature %q", key)
		}
	}
}

func TestDefaultsPerRole(t *testing.T) {
	admin := DefaultsPerRole("ADMIN")
	if admin["settings"] != PermManage {
		t.Errorf("admin should manage settings, got %q", admin["settings"])
	}
	viewer := DefaultsPerRole("VIEWER")
	if viewer["settings"] != PermNone || viewer["dashboard"] != PermRead {
		t.Errorf("unexpected viewer defaults: %+v", viewer)
	}
	custom := DefaultsPerRole("AUDITOR")
	for key, perm := range custom {
		if perm != PermNone {
			t.Errorf("unknown role got %s=%s, want none", key, perm)
		}
	}
}
