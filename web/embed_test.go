// Package web embeds the panel's static UI (design doc §11: no framework,
// plain ES module + JSON locales).
package web

import (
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

	// 3. Dynamic keys referenced in app.js via t("...") must exist too.
	js, err := fs.ReadFile(FS, "js/app.js")
	if err != nil {
		t.Fatal(err)
	}
	tre := regexp.MustCompile(`\bt\(\s*"([^"]+)"`)
	for _, m := range tre.FindAllStringSubmatch(string(js), -1) {
		if _, ok := en[m[1]]; !ok {
			t.Errorf("app.js key %q missing from en.json", m[1])
		}
		if _, ok := tr[m[1]]; !ok {
			t.Errorf("app.js key %q missing from tr.json", m[1])
		}
	}
}

func TestEmbeddedFilesPresent(t *testing.T) {
	for _, path := range []string{
		"index.html", "css/style.css", "js/app.js",
		"locales/en.json", "locales/tr.json",
	} {
		if _, err := fs.ReadFile(FS, path); err != nil {
			t.Errorf("embedded file %s: %v", path, err)
		}
	}
}
