package web

import (
	"embed"
	"io/fs"
)

//go:embed assets/*
var rawAssets embed.FS

// Assets returns the embedded web UI and dictionary filesystem rooted at assets/.
func Assets() fs.FS {
	sub, err := fs.Sub(rawAssets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}
