package shell

import (
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"runtime"
)

func revealInFileManager(path string) error {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("explorer.exe", "/select,", path).Start()
		return nil
	case "darwin":
		return startCommand("open", "-R", path)
	default:
		return revealOnLinux(path)
	}
}

func revealOnLinux(path string) error {
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	err := exec.Command("gdbus", "call", "--session",
		"--dest", "org.freedesktop.FileManager1",
		"--object-path", "/org/freedesktop/FileManager1",
		"--method", "org.freedesktop.FileManager1.ShowItems",
		fmt.Sprintf("['%s']", uri), "").Run()
	if err == nil {
		return nil
	}
	return startCommand("xdg-open", filepath.Dir(path))
}

func startCommand(name string, args ...string) error {
	if err := exec.Command(name, args...).Start(); err != nil {
		return fmt.Errorf("run %s: %w", name, err)
	}
	return nil
}
