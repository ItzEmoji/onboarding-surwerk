// Command dist puts all files of a release into build/program and packs them
// into the archive in out/. The MSI is built from the same folder. It is written
// in Go so that the same command works on Linux and Windows.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const program = "build/program" // the content of the later program folder

func main() {
	version := os.Getenv("SURRWERK_VERSION")
	if version == "" {
		version = "dev"
	}
	if err := run(version); err != nil {
		log.Fatal(err)
	}
}

func run(version string) error {
	for _, folder := range []string{"out", program} {
		if err := os.RemoveAll(folder); err != nil {
			return err
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
	}
	if err := writeResource(version); err != nil {
		return fmt.Errorf("file properties: %w", err)
	}
	defer func() { _ = os.Remove(resource) }()
	commit, err := exec.Command("git", "rev-parse", "--short=12", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	const set = " -X github.com/ItzEmoji/onboarding-surwerk/internal/version."
	build := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w"+set+"Version="+version+
		set+"Commit="+strings.TrimSpace(string(commit))+set+"Date="+time.Now().UTC().Format("2006-01-02T15:04Z"),
		"-o", program+"/surrwerk-tickets.exe", "./cmd/surrwerk-tickets")
	build.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if err := copyFiles(); err != nil {
		return err
	}
	if err := writeLicence("LICENSE.md", "build/licence.rtf"); err != nil {
		return fmt.Errorf("licence for the MSI: %w", err)
	}
	name := fmt.Sprintf("surrwerk-tickets_%s_windows_amd64.zip", version)
	if err := writeArchive(filepath.Join("out", name)); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	return writeChecksum(filepath.Join("out", name), name)
}

// copyFiles adds everything that is delivered beside the program itself.
func copyFiles() error {
	for _, name := range []string{"config.example.toml", "README.md", "LICENSE.md", "internal/about/licences.txt"} {
		if err := copyFile(name, filepath.Join(program, filepath.Base(name))); err != nil {
			return err
		}
	}
	return filepath.WalkDir("powershell", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(path, ".Tests.ps1") {
			return err
		}
		return copyFile(path, filepath.Join(program, path))
	})
}

func copyFile(source, target string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0o644)
}

func writeArchive(target string) (err error) {
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	archive := zip.NewWriter(file)
	if err := archive.AddFS(os.DirFS(program)); err != nil {
		return err
	}
	return archive.Close()
}

// writeLicence converts the licence to RTF, the only format that the pages of
// an MSI can show.
func writeLicence(source, target string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("{\\rtf1\\ansi\\deff0{\\fonttbl{\\f0 Segoe UI;}}\\fs16\n")
	for _, char := range strings.ReplaceAll(string(data), "\r", "") {
		switch {
		case char == '\n':
			b.WriteString("\\par\n")
		case char == '\\' || char == '{' || char == '}':
			b.WriteString("\\" + string(char))
		case char > 126:
			fmt.Fprintf(&b, "\\u%d?", char)
		default:
			b.WriteRune(char)
		}
	}
	b.WriteString("}")
	return os.WriteFile(target, []byte(b.String()), 0o644)
}

func writeChecksum(path, name string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	line := fmt.Sprintf("%x  %s\n", hash.Sum(nil), name)
	return os.WriteFile(path+".sha256", []byte(line), 0o644)
}
