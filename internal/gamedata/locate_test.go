package gamedata

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindRootWAD(t *testing.T) {
	root := t.TempDir()
	wad := filepath.Join(root, "Data", "GameData", "Root.wad")
	if err := os.MkdirAll(filepath.Dir(wad), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wad, nil, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WIZARD101_ROOT_WAD", "")
	t.Setenv("WIZARD101_EXE", filepath.Join(root, "Bin", "WizardGraphicalClient.exe"))
	if got := FindRootWAD(); got != wad {
		t.Fatalf("installation lookup returned %q, want %q", got, wad)
	}
	override := filepath.Join(root, "custom.wad")
	t.Setenv("WIZARD101_ROOT_WAD", override)
	if got := FindRootWAD(); got != override {
		t.Fatalf("archive override returned %q, want %q", got, override)
	}
}
