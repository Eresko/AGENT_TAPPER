//go:build !windows

package plugin_version

import "fmt"

type Version struct {
	FileVersion    string
	ProductVersion string
}

func Read(path string) (Version, error) {
	return Version{}, fmt.Errorf("Windows version.dll is unavailable on this platform (requested %q)", path)
}
