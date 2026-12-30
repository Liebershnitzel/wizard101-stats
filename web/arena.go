// Package web contains the self-contained Wizard101 practice dashboard.
package web

import (
	"embed"
	"net/http"
)

//go:embed index.html arena.css arena.js forecast.js combatdb.js guide.js encounters.js creatures.json guide.css art fonts
var files embed.FS

func Handler() http.Handler {
	return http.FileServer(http.FS(files))
}
