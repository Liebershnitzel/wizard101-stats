package gamedata

import (
	"os"
	"path/filepath"
	"runtime"
)

// FindRootWAD locates an installed game archive for extraction. An explicit
// archive path is authoritative so a bad override produces a useful error.
func FindRootWAD() string {
	if path := os.Getenv("WIZARD101_ROOT_WAD"); path != "" {
		return path
	}
	var roots []string
	if exe := os.Getenv("WIZARD101_EXE"); exe != "" {
		roots = append(roots, filepath.Dir(filepath.Dir(exe)))
	}
	if runtime.GOOS == "windows" {
		for _, key := range []string{"ProgramData", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432"} {
			if dir := os.Getenv(key); dir != "" {
				roots = append(roots, filepath.Join(dir, "KingsIsle Entertainment", "Wizard101"),
					filepath.Join(dir, "Steam", "steamapps", "common", "Wizard101"))
			}
		}
		for _, drive := range []string{"C:", "D:", "E:"} {
			roots = append(roots, drive+"/SteamLibrary/steamapps/common/Wizard101")
		}
	} else {
		roots = append(roots,
			"/mnt/c/ProgramData/KingsIsle Entertainment/Wizard101",
			"/mnt/c/Program Files (x86)/Steam/steamapps/common/Wizard101",
			"/mnt/c/Program Files (x86)/KingsIsle Entertainment/Wizard101",
			"/mnt/d/SteamLibrary/steamapps/common/Wizard101",
			"/mnt/e/SteamLibrary/steamapps/common/Wizard101")
	}
	for _, root := range roots {
		for _, rel := range []string{"Data/GameData/Root.wad", "Root.wad"} {
			path := filepath.Join(root, rel)
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				return path
			}
		}
	}
	return ""
}
