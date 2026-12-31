// Command dist puts all files of a release into build/program and packs them
// into the archive in out/. The MSI is built from the same folder. It is written
// in Go so that the same command works on Linux and Windows. "dist checksums"
// only writes the checksums of out/ again.
package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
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
	if len(os.Args) == 2 && os.Args[1] == "checksums" {
		if err := writeChecksums("out", "SHA256SUMS"); err != nil {
			log.Fatal(err)
		}
		return
	}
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
	if err := writeChecksums(program, "files.sha256"); err != nil {
		return err
	}
	if err := writeLicence("LICENSE.md", "build/licence.rtf"); err != nil {
		return fmt.Errorf("licence for the MSI: %w", err)
	}
	name := fmt.Sprintf("surrwerk-tickets_%s_windows_amd64.zip", version)
	if err := writeArchive(filepath.Join("out", name)); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	// The release workflow adds the MSI and writes the checksums again.
	if err := copyFile("installer/install.ps1", "out/install.ps1"); err != nil {
		return err
	}
	return writeChecksums("out", "SHA256SUMS")
}

// copyFiles adds everything that is delivered beside the program itself.
func copyFiles() error {
	for _, name := range []string{"config.example.toml", "README.md", "LICENSE.md", "internal/about/licences.txt"} {
		if err := copyFile(name, filepath.Join(program, filepath.Base(name))); err != nil {
			return err
		}
	}
	for source, target := range map[string]string{"installer/install.ps1": "install.ps1", "installer/install.cmd": "install.cmd", "installer/dependencies.json": "dependencies.json"} {
		if err := copyFile(source, filepath.Join(program, target)); err != nil {
			return err
		}
	}
	for source, target := range map[string]string{"installer/modules": "modules", "powershell": "powershell"} {
		err := fs.WalkDir(os.DirFS(source), ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || strings.HasSuffix(path, ".Tests.ps1") {
				return err
			}
			return copyFile(filepath.Join(source, path), filepath.Join(program, target, path))
		})
		if err != nil {
			return err
		}
	}
	return nil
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

// writeChecksums lists all files of a folder in the format of sha256sum.
func writeChecksums(folder, list string) error {
	var b strings.Builder
	err := fs.WalkDir(os.DirFS(folder), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || path == list {
			return err
		}
		data, err := os.ReadFile(filepath.Join(folder, path))
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(&b, "%x  %s\n", sha256.Sum256(data), path)
		return err
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, list), []byte(b.String()), 0o644)
}
