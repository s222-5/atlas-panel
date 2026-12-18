// Package web embeds the panel's static UI (design doc §11: no framework,
// plain ES module + JSON locales).
package web

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// localeKeys loads one locale file into a set.
func localeKeys(t *testing.T, name string) map[string]struct{} {
	t.Helper()
	data, err := fs.ReadFile(FS, "locales/"+name)
	if err != nil {
		t.Fatal(err)
	}
	// The locales are flat key/value JSON objects; a light parse avoids a
	// dependency on encoding/json for what is a static test of parity.
	keys := make(map[string]struct{})
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
		if !strings.HasPrefix(line, `"`) {
			continue
		}
		parts := strings.SplitN(line, `":`, 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimPrefix(parts[0], `"`)
		if key != "" {
			keys[key] = struct{}{}
		}
	}
	if len(keys) == 0 {
		t.Fatalf("no keys parsed from %s", name)
	}
	return keys
}

func TestLocalesHaveParityAndCoverMarkup(t *testing.T) {
	en := localeKeys(t, "en.json")
	tr := localeKeys(t, "tr.json")

	// 1. English and Turkish must define exactly the same keys.
	for k := range en {
		if _, ok := tr[k]; !ok {
			t.Errorf("key %q missing from tr.json", k)
		}
	}
	for k := range tr {
		if _, ok := en[k]; !ok {
			t.Errorf("key %q missing from en.json", k)
		}
	}

	// 2. Every data-i18n attribute in index.html must exist in both locales.
	html, err := fs.ReadFile(FS, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`data-i18n="([^"]+)"`)
	for _, m := range re.FindAllStringSubmatch(string(html), -1) {
		if _, ok := en[m[1]]; !ok {
			t.Errorf("markup key %q missing from en.json", m[1])
		}
		if _, ok := tr[m[1]]; !ok {
			t.Errorf("markup key %q missing from tr.json", m[1])
		}
	}

	// 3. Dynamic keys referenced in JS files via t("...") must exist too.
	err = fs.WalkDir(FS, "js", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".js") {
			return err
		}
		js, rerr := fs.ReadFile(FS, path)
		if rerr != nil {
			return rerr
		}
		tre := regexp.MustCompile(`\bt\(\s*"([^"]+)"`)
		for _, m := range tre.FindAllStringSubmatch(string(js), -1) {
			if _, ok := en[m[1]]; !ok {
				t.Errorf("%s key %q missing from en.json", path, m[1])
			}
			if _, ok := tr[m[1]]; !ok {
				t.Errorf("%s key %q missing from tr.json", path, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEmbeddedFilesPresent(t *testing.T) {
	for _, path := range []string{
		"index.html", "css/style.css", "js/app.js",
		"js/core/theme.js", "js/core/responsive.js", "js/core/i18n.js",
		"js/core/api.js", "js/core/state.js", "js/core/router.js",
		"js/views/auth.js", "js/views/dashboard.js", "js/views/services.js",
		"js/views/activity.js", "js/views/files.js", "js/views/terminal.js",
		"js/views/accounts.js", "js/views/profile.js",
		"locales/en.json", "locales/tr.json",
		"vendor/import-map.json", "vendor/MANIFEST.json",
		"vendor/xterm/xterm.mjs", "vendor/xterm/xterm.css",
		"vendor/xterm/addon-fit.mjs", "vendor/xterm/addon-web-links.mjs",
	} {
		if _, err := fs.ReadFile(FS, path); err != nil {
			t.Errorf("embedded file %s: %v", path, err)
		}
	}
}

// TestImportMapTargetsExist guards the vendored-ESM wiring: every target in
// vendor/import-map.json must be embedded AND referenced by the inline import
// map in index.html (a stale inline map would 404 at runtime).
func TestImportMapTargetsExist(t *testing.T) {
	raw, err := fs.ReadFile(FS, "vendor/import-map.json")
	if err != nil {
		t.Fatal(err)
	}

	// Minimal JSON extraction: the file is machine-generated flat string pairs.
	imports := make(map[string]string)
	for _, m := range regexp.MustCompile(`"([^"]+)":\s*"(/vendor/[^"]+)"`).FindAllStringSubmatch(string(raw), -1) {
		imports[m[1]] = m[2]
	}
	if len(imports) == 0 {
		t.Fatal("no imports parsed from vendor/import-map.json")
	}

	for name, target := range imports {
		if _, err := fs.ReadFile(FS, strings.TrimPrefix(target, "/")); err != nil {
			t.Errorf("import %q -> %s: %v", name, target, err)
		}
	}

	html, err := fs.ReadFile(FS, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	for name, target := range imports {
		want := fmt.Sprintf("%q: %q", name, target)
		if !strings.Contains(string(html), want) {
			t.Errorf("index.html inline import map missing entry %s", want)
		}
	}
}

// The embedded UI must not request the external font stylesheet blocked by CSP.
func TestNoExternalFontStylesheet(t *testing.T) {
	html, err := fs.ReadFile(FS, "index.html")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), "fonts.googleapis.com") || strings.Contains(string(html), "fonts.gstatic.com") {
		t.Fatal("embedded UI must use local font fallbacks")
	}
}
