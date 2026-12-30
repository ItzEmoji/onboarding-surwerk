// Command dist builds the release archive and its checksum in out/. It is
// written in Go so that the same command works on Linux and Windows.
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

const exe = "out/surrwerk-tickets.exe"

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
	if err := os.RemoveAll("out"); err != nil {
		return err
	}
	if err := os.MkdirAll("out", 0o755); err != nil {
		return err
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
		"-o", exe, "./cmd/surrwerk-tickets")
	build.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	name := fmt.Sprintf("surrwerk-tickets_%s_windows_amd64.zip", version)
	if err := writeArchive(filepath.Join("out", name)); err != nil {
		return fmt.Errorf("archive: %w", err)
	}
	// The release uploads out/*, so only the archive and its checksum may stay.
	if err := os.Remove(exe); err != nil {
		return err
	}
	return writeChecksum(filepath.Join("out", name), name)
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
	if err := addFile(archive, exe, "surrwerk-tickets.exe"); err != nil {
		return err
	}
	for _, name := range []string{"config.example.toml", "README.md", "LICENSE.md", "internal/about/licences.txt"} {
		if err := addFile(archive, name, filepath.Base(name)); err != nil {
			return err
		}
	}
	err = filepath.WalkDir("powershell", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		return addFile(archive, path, filepath.ToSlash(path))
	})
	if err != nil {
		return err
	}
	return archive.Close()
}

func addFile(archive *zip.Writer, source, name string) error {
	data, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	writer, err := archive.Create(name)
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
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
