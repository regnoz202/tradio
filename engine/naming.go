package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func UniqueFileName(name string, taken func(string) bool) string {
	if !taken(name) {
		return name
	}
	base, ext := splitExtension(name)
	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if !taken(candidate) {
			return candidate
		}
	}
}

func splitExtension(name string) (string, string) {
	ext := filepath.Ext(name)
	if ext == "" || ext == name {
		return name, ""
	}
	base := strings.TrimSuffix(name, ext)
	if strings.HasSuffix(strings.ToLower(base), ".tar") {
		return base[:len(base)-4], base[len(base)-4:] + ext
	}
	return base, ext
}

func moveToFinalName(dir, partName, wanted string) (string, error) {
	partPath := filepath.Join(dir, partName)
	ownPart := wanted + PartFileSuffix
	taken := map[string]bool{}
	for i := 0; i < maxNameCandidates; i++ {
		name := UniqueFileName(wanted, func(n string) bool {
			if taken[n] || pathExists(filepath.Join(dir, n)) {
				return true
			}
			return n+PartFileSuffix != ownPart && pathExists(filepath.Join(dir, n+PartFileSuffix))
		})
		err := renameNoReplace(partPath, filepath.Join(dir, name))
		if err == nil {
			return name, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		taken[name] = true
	}
	return "", errors.New("no free final file name")
}

func renameNoReplace(from, to string) error {
	linkErr := os.Link(from, to)
	if linkErr == nil {
		if err := os.Remove(from); err != nil {
			return fmt.Errorf("remove part file after link: %w", err)
		}
		return nil
	}
	if errors.Is(linkErr, fs.ErrExist) {
		return linkErr
	}
	if pathExists(to) {
		return fs.ErrExist
	}
	if err := os.Rename(from, to); err != nil {
		return fmt.Errorf("rename part file: %w", err)
	}
	return nil
}
