package webpobapp

import (
	"embed"
	"io/fs"
)

//go:embed all:app
var raw embed.FS

// Assets returns the locally vendored WebPoB static files (rooted at app/).
func Assets() fs.FS {
	sub, err := fs.Sub(raw, "app")
	if err != nil {
		panic(err)
	}
	return sub
}
