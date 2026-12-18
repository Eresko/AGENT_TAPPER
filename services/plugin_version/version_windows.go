//go:build windows

package plugin_version

import (
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	versionDLL             = syscall.NewLazyDLL("version.dll")
	getFileVersionInfoSize = versionDLL.NewProc("GetFileVersionInfoSizeW")
	getFileVersionInfo     = versionDLL.NewProc("GetFileVersionInfoW")
	verQueryValue          = versionDLL.NewProc("VerQueryValueW")
)

type Version struct {
	FileVersion    string
	ProductVersion string
}

func Read(path string) (Version, error) {
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return Version{}, fmt.Errorf("encode DLL path: %w", err)
	}
	var handle uint32
	size, _, callErr := getFileVersionInfoSize.Call(uintptr(unsafe.Pointer(pathPtr)), uintptr(unsafe.Pointer(&handle)))
	if size == 0 {
		return Version{}, fmt.Errorf("GetFileVersionInfoSizeW(%q): %w", path, callErr)
	}
	buffer := make([]byte, size)
	if ret, _, callErr := getFileVersionInfo.Call(
		uintptr(unsafe.Pointer(pathPtr)),
		0,
		size,
		uintptr(unsafe.Pointer(&buffer[0])),
	); ret == 0 {
		return Version{}, fmt.Errorf("GetFileVersionInfoW(%q): %w", path, callErr)
	}

	translation := "040904b0"
	if lang, ok := queryString(buffer, `\VarFileInfo\Translation`); ok && len(lang) >= 4 {
		// Translation is a binary LANGID/code-page pair. The common Unicode
		// resource is represented by the first four bytes as hex.
		translation = fmt.Sprintf("%02x%02x%02x%02x", lang[1], lang[0], lang[3], lang[2])
	}
	fileVersionRaw, fileOK := queryString(buffer, `\StringFileInfo\`+translation+`\FileVersion`)
	productVersionRaw, productOK := queryString(buffer, `\StringFileInfo\`+translation+`\ProductVersion`)
	if !fileOK && !productOK {
		return Version{}, fmt.Errorf("version strings are missing in %q", path)
	}
	return Version{
		FileVersion:    utf16BytesToString(fileVersionRaw),
		ProductVersion: utf16BytesToString(productVersionRaw),
	}, nil
}

func queryString(buffer []byte, subBlock string) ([]byte, bool) {
	blockPtr, err := syscall.UTF16PtrFromString(subBlock)
	if err != nil {
		return nil, false
	}
	var value uintptr
	var length uint32
	ret, _, _ := verQueryValue.Call(
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(blockPtr)),
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&length)),
	)
	if ret == 0 || value == 0 || length == 0 {
		return nil, false
	}
	return utf16Bytes((*uint16)(unsafe.Pointer(value)), length), true
}

func utf16Bytes(ptr *uint16, length uint32) []byte {
	words := unsafe.Slice(ptr, length)
	result := make([]byte, 0, len(words)*2)
	for _, word := range words {
		result = append(result, byte(word), byte(word>>8))
	}
	return result
}

func utf16BytesToString(data []byte) string {
	if len(data)%2 != 0 {
		return string(data)
	}
	words := make([]uint16, len(data)/2)
	for i := range words {
		words[i] = uint16(data[i*2]) | uint16(data[i*2+1])<<8
	}
	val := string(utf16.Decode(words))
	return strings.TrimSpace(strings.TrimRight(val, "\x00"))
}
