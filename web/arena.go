// Package web contains the self-contained Wizard101 practice dashboard.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed index.html arena.css arena.js forecast.js combatdb.js guide.js encounters.js creatures.json guide.css art fonts
var files embed.FS

// Artwork shares the packaged dashboard textures with the native forecast.
func Artwork(name string) (fs.File, error) {
	return files.Open("art/" + name)
}

func Handler() http.Handler {
	return http.FileServer(http.FS(files))
}
