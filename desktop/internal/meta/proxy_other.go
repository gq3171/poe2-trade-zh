//go:build !windows

package meta

import "net/url"

func detectPlatformProxy() *url.URL {
	return nil
}
