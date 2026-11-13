package engine

import (
	"path/filepath"
	"strings"
)

type Category string

const (
	CategoryVideo     Category = "Video"
	CategoryMusic     Category = "Music"
	CategoryDocuments Category = "Documents"
	CategoryArchives  Category = "Archives"
	CategoryPrograms  Category = "Programs"
	CategoryOther     Category = "Other"
)

var AllCategories = []Category{
	CategoryVideo, CategoryMusic, CategoryDocuments, CategoryArchives, CategoryPrograms, CategoryOther,
}

var categoryExtensions = map[Category][]string{
	CategoryVideo:     {"mp4", "mkv", "webm", "mov", "avi", "m4v"},
	CategoryMusic:     {"mp3", "flac", "wav", "aac", "ogg", "m4a", "opus"},
	CategoryDocuments: {"pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx", "txt", "csv", "epub", "md", "odt", "ods"},
	CategoryArchives:  {"zip", "rar", "7z", "tar", "gz", "tgz", "bz2", "xz", "zst"},
	CategoryPrograms:  {"exe", "msi", "dmg", "pkg", "deb", "rpm", "appimage", "apk", "iso"},
}

var extensionCategory = buildExtensionIndex()

func buildExtensionIndex() map[string]Category {
	index := make(map[string]Category)
	for category, extensions := range categoryExtensions {
		for _, ext := range extensions {
			index[ext] = category
		}
	}
	return index
}

func CategoryFor(fileName string) Category {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(fileName)), ".")
	if category, ok := extensionCategory[ext]; ok {
		return category
	}
	return CategoryOther
}

func ParseCategory(value string) (Category, bool) {
	for _, c := range AllCategories {
		if strings.EqualFold(string(c), value) {
			return c, true
		}
	}
	return "", false
}

func IsKnownDownloadExtension(fileName string) bool {
	return CategoryFor(fileName) != CategoryOther
}
