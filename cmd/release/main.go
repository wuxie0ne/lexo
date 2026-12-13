// Command release builds portable ZIPs. Run it from the project root after pnpm build.
package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	usage     = "usage: go run ./cmd/release [macos-arm64|windows-amd64]"
	outputDir = "release"
	macIcon   = "assets/app.icns"
	macBundle = "Lexo.app/Contents/"
)

//go:embed Info.plist
var infoPlist []byte

type target struct {
	name, goos, goarch, executable, tags, ldflags string
}

var targets = []target{
	// The internal Go linker ad-hoc signs darwin/arm64 executables.
	{"macos-arm64", "darwin", "arm64", "lexo", "production,purego", "-linkmode=internal"},
	{"windows-amd64", "windows", "amd64", "lexo.exe", "production", "-s -w -H windowsgui"},
}

func selectTargets(args []string) ([]target, error) {
	switch len(args) {
	case 0:
		return targets, nil
	case 1:
		for _, t := range targets {
			if args[0] == t.name {
				return []target{t}, nil
			}
		}
		return nil, fmt.Errorf("unsupported target %q\n%s", args[0], usage)
	default:
		return nil, errors.New(usage)
	}
}

func (t target) buildCommand(executable string) *exec.Cmd {
	cmd := exec.Command("go", "build", "-mod=readonly", "-trimpath", "-tags="+t.tags, "-ldflags="+t.ldflags, "-o", executable, ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+t.goos, "GOARCH="+t.goarch)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd
}

func (t target) archivePath() string {
	return filepath.Join(outputDir, "lexo-"+t.name+".zip")
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	selected, err := selectTargets(args)
	if err != nil {
		return err
	}
	if err := requireFile("dist/index.html"); err != nil {
		return fmt.Errorf("frontend not ready (run pnpm build first): %w", err)
	}
	for _, t := range selected {
		if t.goos == "darwin" {
			if err := requireFile(macIcon); err != nil {
				return fmt.Errorf("macOS bundle icon: %w", err)
			}
		}
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}
	for _, t := range selected {
		if err := buildArchive(t); err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
		fmt.Println(t.archivePath())
	}
	return nil
}

func requireFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	return nil
}

func buildArchive(t target) (err error) {
	// Stage beside the destination so publishing doesn't cross filesystems.
	stage, err := os.MkdirTemp(outputDir, "."+t.name+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if cleanupErr := os.RemoveAll(stage); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("clean up staging: %w", cleanupErr))
		}
	}()

	executable := filepath.Join(stage, t.executable)
	if err := t.buildCommand(executable).Run(); err != nil {
		return fmt.Errorf("go build: %w", err)
	}

	archive, err := os.Create(filepath.Join(stage, "archive.zip"))
	if err != nil {
		return err
	}
	if err := errors.Join(writeZIP(archive, t, executable, macIcon), archive.Close()); err != nil {
		return fmt.Errorf("write ZIP: %w", err)
	}
	return os.Rename(archive.Name(), t.archivePath())
}

func writeZIP(w io.Writer, t target, executable, icon string) error {
	zw := zip.NewWriter(w)
	if t.goos == "darwin" {
		if err := addZIPEntry(zw, macBundle+"Info.plist", 0o644, bytes.NewReader(infoPlist)); err != nil {
			return err
		}
		if err := addZIPFile(zw, macBundle+"MacOS/"+t.executable, 0o755, executable); err != nil {
			return err
		}
		if err := addZIPFile(zw, macBundle+"Resources/app.icns", 0o644, icon); err != nil {
			return err
		}
	} else if err := addZIPFile(zw, t.executable, 0o755, executable); err != nil {
		return err
	}
	return zw.Close()
}

func addZIPFile(zw *zip.Writer, name string, mode fs.FileMode, source string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	return addZIPEntry(zw, name, mode, f)
}

func addZIPEntry(zw *zip.Writer, name string, mode fs.FileMode, src io.Reader) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(mode)
	entry, err := zw.CreateHeader(header)
	if err == nil {
		_, err = io.Copy(entry, src)
	}
	if err != nil {
		return fmt.Errorf("archive %q: %w", name, err)
	}
	return nil
}
