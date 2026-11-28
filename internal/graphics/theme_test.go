package graphics

import "testing"

func TestThemePresetsAndHex(t *testing.T) {
	if len(BuiltinThemes) < 4 {
		t.Fatalf("expected at least 4 built-in themes, got %d", len(BuiltinThemes))
	}
	SetTheme("dark")
	if got := CurrentTheme().Name; got != "dark" {
		t.Fatalf("CurrentTheme().Name = %q, want dark", got)
	}
	c, ok := ParseHexColor("#1D6FD1")
	if !ok || c.R == 0 || c.B == 0 || c.A != 1.0 {
		t.Fatalf("ParseHexColor(#1D6FD1) = %+v, ok=%v", c, ok)
	}
	SetCustomTheme("cream", map[string]string{
		"accent": "#1D6FD1",
	})
	if got := CurrentTheme(); got.Name != "custom" || got.Accent != c {
		t.Fatalf("SetCustomTheme failed: %+v", got)
	}
	SetTheme("auto")
	if got := CurrentTheme().Name; got != "auto" {
		t.Fatalf("CurrentTheme().Name = %q, want auto", got)
	}
	SetTheme("cream")
}
