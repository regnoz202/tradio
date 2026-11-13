package engine

import (
	"mime"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	maxFileNameBytes = 200
	fallbackFileName = "download"
	maxExtensionLen  = 16
)

var contentTypeExtensions = map[string]string{
	"application/zip":                         ".zip",
	"application/x-zip-compressed":            ".zip",
	"application/pdf":                         ".pdf",
	"application/gzip":                        ".gz",
	"application/x-gzip":                      ".gz",
	"application/x-7z-compressed":             ".7z",
	"application/vnd.rar":                     ".rar",
	"application/x-rar-compressed":            ".rar",
	"application/x-tar":                       ".tar",
	"application/x-xz":                        ".xz",
	"application/x-bzip2":                     ".bz2",
	"application/zstd":                        ".zst",
	"application/x-msdownload":                ".exe",
	"application/x-msi":                       ".msi",
	"application/x-apple-diskimage":           ".dmg",
	"application/x-iso9660-image":             ".iso",
	"application/vnd.debian.binary-package":   ".deb",
	"application/x-rpm":                       ".rpm",
	"application/vnd.android.package-archive": ".apk",
	"application/epub+zip":                    ".epub",
	"application/msword":                      ".doc",
	"application/json":                        ".json",
	"video/mp4":                               ".mp4",
	"video/webm":                              ".webm",
	"video/x-matroska":                        ".mkv",
	"video/quicktime":                         ".mov",
	"video/x-msvideo":                         ".avi",
	"audio/mpeg":                              ".mp3",
	"audio/flac":                              ".flac",
	"audio/wav":                               ".wav",
	"audio/ogg":                               ".ogg",
	"audio/aac":                               ".aac",
	"audio/mp4":                               ".m4a",
	"audio/opus":                              ".opus",
	"text/plain":                              ".txt",
	"text/csv":                                ".csv",
	"text/markdown":                           ".md",
	"image/png":                               ".png",
	"image/jpeg":                              ".jpg",
	"image/gif":                               ".gif",
	"image/webp":                              ".webp",
}

var windowsReservedNames = buildReservedNames()

func buildReservedNames() map[string]bool {
	names := map[string]bool{"CON": true, "PRN": true, "AUX": true, "NUL": true}
	for _, prefix := range []string{"COM", "LPT"} {
		for digit := '1'; digit <= '9'; digit++ {
			names[prefix+string(digit)] = true
		}
	}
	return names
}

func ResolveFileName(contentDisposition string, finalURL *url.URL, contentType string) string {
	name := fileNameFromDisposition(contentDisposition)
	if name == "" {
		name = fileNameFromURL(finalURL)
	}
	if name == "" {
		name = fallbackFileName
	}
	if filepath.Ext(name) == "" {
		name += extensionForContentType(contentType)
	}
	return SanitizeFileName(name)
}

func fileNameFromURL(u *url.URL) string {
	if u == nil {
		return ""
	}
	base := path.Base(u.Path)
	if base == "/" || base == "." {
		return ""
	}
	return baseName(base)
}

func extensionForContentType(contentType string) string {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	return contentTypeExtensions[strings.ToLower(mediaType)]
}

func fileNameFromDisposition(value string) string {
	params := parseDispositionParams(value)
	if extended, ok := params["filename*"]; ok {
		if decoded, ok := decodeExtendedValue(extended); ok && baseName(decoded) != "" {
			return baseName(decoded)
		}
	}
	return baseName(params["filename"])
}

func baseName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	if name == "." || name == ".." {
		return ""
	}
	return name
}

func parseDispositionParams(value string) map[string]string {
	params := make(map[string]string)
	parts := splitParams(value)
	for _, part := range parts[min(1, len(parts)):] {
		key, val, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		if _, exists := params[key]; !exists {
			params[key] = unquote(strings.TrimSpace(val))
		}
	}
	return params
}

func splitParams(value string) []string {
	var parts []string
	var current strings.Builder
	inQuotes, escaped := false, false
	for _, r := range value {
		switch {
		case escaped:
			escaped = false
		case r == '\\' && inQuotes:
			escaped = true
		case r == '"':
			inQuotes = !inQuotes
		case r == ';' && !inQuotes:
			parts = append(parts, current.String())
			current.Reset()
			continue
		}
		current.WriteRune(r)
	}
	return append(parts, current.String())
}

func unquote(value string) string {
	if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
		return value
	}
	var out strings.Builder
	escaped := false
	for _, r := range value[1 : len(value)-1] {
		if r == '\\' && !escaped {
			escaped = true
			continue
		}
		escaped = false
		out.WriteRune(r)
	}
	return out.String()
}

func decodeExtendedValue(value string) (string, bool) {
	charset, rest, found := strings.Cut(value, "'")
	if !found {
		return "", false
	}
	_, encoded, found := strings.Cut(rest, "'")
	if !found {
		return "", false
	}
	decoded, err := url.PathUnescape(encoded)
	if err != nil {
		return "", false
	}
	switch strings.ToLower(charset) {
	case "utf-8":
		return decoded, utf8.ValidString(decoded)
	case "iso-8859-1":
		return latin1ToUTF8(decoded), true
	default:
		return "", false
	}
}

func latin1ToUTF8(s string) string {
	runes := make([]rune, 0, len(s))
	for i := 0; i < len(s); i++ {
		runes = append(runes, rune(s[i]))
	}
	return string(runes)
}

func SanitizeFileName(name string) string {
	name = replaceForbidden(strings.ToValidUTF8(name, "_"))
	name = trimName(name)
	name = trimName(truncateKeepingExtension(name, maxFileNameBytes))
	if name == "" {
		return fallbackFileName
	}
	if isReservedName(name) {
		name = trimName(truncateKeepingExtension("_"+name, maxFileNameBytes))
	}
	return name
}

func replaceForbidden(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7F || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
}

func trimName(name string) string {
	return strings.TrimLeft(strings.TrimRight(name, ". "), " ")
}

func isReservedName(name string) bool {
	base, _, _ := strings.Cut(name, ".")
	return windowsReservedNames[strings.ToUpper(strings.TrimRight(base, " "))]
}

func truncateKeepingExtension(name string, limit int) string {
	if len(name) <= limit {
		return name
	}
	ext := filepath.Ext(name)
	if len(ext) > maxExtensionLen || len(ext) >= limit {
		ext = ""
	}
	base := strings.TrimSuffix(name, ext)
	return truncateUTF8(base, limit-len(ext)) + ext
}

func truncateUTF8(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
