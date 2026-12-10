package bot

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestFlexPaletteMatchesAppTheme checks that the LINE Flex palette still equals
// the lmm-light daisyUI theme in frontend/src/app.css.
func TestFlexPaletteMatchesAppTheme(t *testing.T) {
	cssPath := filepath.Join("..", "..", "..", "..", "frontend", "src", "app.css")
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		t.Skipf("frontend theme not available (%v); skipping palette check", err)
	}
	css := string(raw)

	start := strings.Index(css, "name: 'lmm-light'")
	if start < 0 {
		t.Fatalf("lmm-light theme block not found in %s", cssPath)
	}
	block := css[start:]
	if end := strings.Index(block, "}"); end >= 0 {
		block = block[:end]
	}

	varPattern := regexp.MustCompile(`--color-([a-z0-9-]+):\s*(#[0-9a-fA-F]{6})\s*;`)
	vars := map[string]string{}
	for _, m := range varPattern.FindAllStringSubmatch(block, -1) {
		vars[m[1]] = strings.ToLower(m[2])
	}

	cases := map[string]struct{ token, colour string }{
		"base-content": {"base-content", flexText},
		"base-200":     {"base-200", flexSurface},
		"base-300":     {"base-300", flexBorder},
		"primary":      {"primary", flexPrimary},
		"success":      {"success", flexSuccess},
		"error":        {"error", flexError},
		"warning":      {"warning", flexWarning},
		"info":         {"info", flexInfo},
	}
	for name, c := range cases {
		got, ok := vars[c.token]
		if !ok {
			t.Errorf("--color-%s missing from lmm-light block", name)
			continue
		}
		if got != strings.ToLower(c.colour) {
			t.Errorf("--color-%s = %s in app.css, flex palette has %s", name, got, c.colour)
		}
	}
}
