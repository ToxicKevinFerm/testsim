// Package addon carries the WoWSims Link addon, which the app installs into the game's AddOns folder.
package addon

import (
	"embed"
	"regexp"
)

//go:embed WoWSimsLink
var Files embed.FS

// The version the addon's .toc states.
func Version() string { return TocVersion(mustRead("WoWSimsLink/WoWSimsLink.toc")) }

var tocVersion = regexp.MustCompile(`(?m)^## Version:\s*(\S+)`)

func TocVersion(toc []byte) string {
	if m := tocVersion.FindSubmatch(toc); m != nil {
		return string(m[1])
	}
	return ""
}

func mustRead(p string) []byte {
	b, err := Files.ReadFile(p)
	if err != nil {
		panic(err)
	}
	return b
}
