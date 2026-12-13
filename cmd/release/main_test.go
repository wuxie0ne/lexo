package main

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSelectTargets(t *testing.T) {
	for _, tt := range []struct {
		args, want []string
	}{
		{nil, []string{"macos-arm64", "windows-amd64"}},
		{[]string{"macos-arm64"}, []string{"macos-arm64"}},
		{[]string{"windows-amd64"}, []string{"windows-amd64"}},
		{[]string{"macos-amd64"}, nil},
		{[]string{"windows-arm64"}, nil},
		{[]string{"linux-amd64"}, nil},
		{[]string{"macos-arm64", "windows-amd64"}, nil},
	} {
		selected, err := selectTargets(tt.args)
		if tt.want == nil {
			if err == nil || !strings.Contains(err.Error(), usage) {
				t.Errorf("selectTargets(%q) error = %v, want usage error", tt.args, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("selectTargets(%q): %v", tt.args, err)
		}
		var got []string
		for _, target := range selected {
			got = append(got, target.name)
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("selectTargets(%q) = %q, want %q", tt.args, got, tt.want)
		}
	}
}

func TestBuildCommand(t *testing.T) {
	t.Setenv("GOOS", "linux")
	t.Setenv("GOARCH", "386")
	t.Setenv("CGO_ENABLED", "1")

	for _, tt := range []struct {
		name, goos, goarch, tags, ldflags string
	}{
		{"macos-arm64", "darwin", "arm64", "production,purego", "-linkmode=internal"},
		{"windows-amd64", "windows", "amd64", "production", "-s -w -H windowsgui"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			selected, err := selectTargets([]string{tt.name})
			if err != nil {
				t.Fatal(err)
			}
			target := selected[0]
			cmd := target.buildCommand("staged executable")
			wantArgs := []string{"go", "build", "-mod=readonly", "-trimpath", "-tags=" + tt.tags, "-ldflags=" + tt.ldflags, "-o", "staged executable", "."}
			if !slices.Equal(cmd.Args, wantArgs) {
				t.Errorf("build args = %q, want %q", cmd.Args, wantArgs)
			}
			env := cmd.Environ()
			for _, want := range []string{"CGO_ENABLED=0", "GOOS=" + tt.goos, "GOARCH=" + tt.goarch} {
				if !slices.Contains(env, want) {
					t.Errorf("build env missing %q", want)
				}
			}
			if path := filepath.ToSlash(target.archivePath()); path != "release/lexo-"+tt.name+".zip" {
				t.Errorf("archive path = %q", path)
			}
		})
	}
}

func TestWriteZIP(t *testing.T) {
	type entry struct {
		mode fs.FileMode
		data string
	}
	for _, tt := range []struct {
		name string
		want map[string]entry
	}{
		{"macos-arm64", map[string]entry{
			"Lexo.app/Contents/Info.plist":         {0o644, string(infoPlist)},
			"Lexo.app/Contents/MacOS/lexo":         {0o755, "executable"},
			"Lexo.app/Contents/Resources/app.icns": {0o644, "icon"},
		}},
		{"windows-amd64", map[string]entry{
			"lexo.exe": {0o755, "executable"},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			selected, err := selectTargets([]string{tt.name})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			exe, icon := filepath.Join(dir, "binary"), filepath.Join(dir, "icon")
			// ZIP modes must be set independently of the host's source modes.
			if err := os.WriteFile(exe, []byte("executable"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(icon, []byte("icon"), 0o600); err != nil {
				t.Fatal(err)
			}
			var data bytes.Buffer
			if err := writeZIP(&data, selected[0], exe, icon); err != nil {
				t.Fatal(err)
			}
			zr, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
			if err != nil {
				t.Fatal(err)
			}
			for name, want := range tt.want {
				content, err := fs.ReadFile(zr, name)
				if err != nil {
					t.Fatal(err)
				}
				if string(content) != want.data {
					t.Errorf("entry %q has unexpected contents", name)
				}
			}
			if len(zr.File) != len(tt.want) {
				t.Errorf("got %d entries, want %d", len(zr.File), len(tt.want))
			}
			for _, f := range zr.File {
				if want, ok := tt.want[f.Name]; !ok {
					t.Errorf("unexpected ZIP entry %q", f.Name)
				} else if got := f.Mode(); got != want.mode {
					t.Errorf("mode for %q = %v, want %v", f.Name, got, want.mode)
				}
			}
		})
	}
}

func TestWriteZIPMissingExecutable(t *testing.T) {
	if err := writeZIP(io.Discard, targets[1], filepath.Join(t.TempDir(), "missing"), ""); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("writeZIP error = %v, want missing file error", err)
	}
}

func TestInfoPlist(t *testing.T) {
	var plist struct {
		XMLName xml.Name `xml:"plist"`
		Keys    []string `xml:"dict>key"`
		Values  []string `xml:"dict>string"`
	}
	if err := xml.Unmarshal(infoPlist, &plist); err != nil {
		t.Fatal(err)
	}
	if len(plist.Keys) != len(plist.Values) {
		t.Fatal("expected each plist key to have a string value")
	}
	values := make(map[string]string)
	for i, key := range plist.Keys {
		values[key] = plist.Values[i]
	}
	for key, want := range map[string]string{
		"CFBundleExecutable":  "lexo",
		"CFBundleIconFile":    "app.icns",
		"CFBundlePackageType": "APPL",
	} {
		if got := values[key]; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}
