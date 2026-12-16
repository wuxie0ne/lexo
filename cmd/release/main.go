// Command release builds a macOS DMG and Windows executables. Run it from the project root after pnpm build.
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/leaanthony/dmg/dmg"
)

const (
	usage     = "usage: go run ./cmd/release [macos-arm64|windows-amd64|windows-arm64]"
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
	{"windows-arm64", "windows", "arm64", "lexo.exe", "production", "-s -w -H windowsgui"},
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

func (t target) outputPath() string {
	ext := ".exe"
	if t.goos == "darwin" {
		ext = ".dmg"
	}
	return filepath.Join(outputDir, "lexo-"+t.name+ext)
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
		if err := buildRelease(t); err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
		fmt.Println(t.outputPath())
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

func buildRelease(t target) (err error) {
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

	if t.goos == "windows" {
		return os.Rename(executable, t.outputPath())
	}
	root := filepath.Join(stage, "volume")
	if err := stageVolume(root, executable, macIcon); err != nil {
		return err
	}
	dmg := filepath.Join(stage, "Lexo.dmg")
	if err := packageDMG(root, dmg); err != nil {
		return fmt.Errorf("package DMG: %w", err)
	}
	return os.Rename(dmg, t.outputPath())
}

func packageDMG(root, output string) error {
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("bash", "cmd/release/dmg.sh", root, output)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}
	if os.Getenv("MACOS_SIGN_IDENTITY") != "" || os.Getenv("MACOS_NOTARY_PROFILE") != "" {
		return errors.New("Developer ID signing and notarization require the macOS release workflow")
	}
	fmt.Fprintln(os.Stderr, "Warning: ad-hoc signing only. Gatekeeper may block this unnotarized build.")
	app := filepath.Join(root, "Lexo.app")
	cmd := exec.Command("rcodesign", "sign", app)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("rcodesign sign (run mise install): %w", err)
	}
	return buildImage(app, output)
}

func buildImage(app, output string) error {
	return dmg.Build(dmg.Options{
		Backend:                dmg.BackendNative,
		VolumeName:             "Lexo",
		OutputPath:             output,
		Files:                  map[string]string{"Lexo.app": app},
		AddApplicationsSymlink: true,
	})
}

func stageVolume(root, executable, icon string) error {
	contents := filepath.Join(root, macBundle)
	for _, dir := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(contents, dir), 0755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), infoPlist, 0644); err != nil {
		return err
	}
	data, err := os.ReadFile(icon)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contents, "Resources", "app.icns"), data, 0644); err != nil {
		return err
	}
	if err := os.Chmod(executable, 0755); err != nil {
		return err
	}
	if err := os.Rename(executable, filepath.Join(contents, "MacOS", "lexo")); err != nil {
		return err
	}
	return os.Symlink("/Applications", filepath.Join(root, "Applications"))
}
