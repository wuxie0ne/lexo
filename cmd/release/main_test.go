package main

import (
	"encoding/xml"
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
		{nil, []string{"macos-arm64", "windows-amd64", "windows-arm64"}},
		{[]string{"macos-arm64"}, []string{"macos-arm64"}},
		{[]string{"windows-amd64"}, []string{"windows-amd64"}},
		{[]string{"macos-amd64"}, nil},
		{[]string{"windows-arm64"}, []string{"windows-arm64"}},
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
		name, goos, goarch, tags, ldflags, ext string
	}{
		{"macos-arm64", "darwin", "arm64", "production,purego", "-linkmode=internal", ".dmg"},
		{"windows-amd64", "windows", "amd64", "production", "-s -w -H windowsgui", ".exe"},
		{"windows-arm64", "windows", "arm64", "production", "-s -w -H windowsgui", ".exe"},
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
			if path := filepath.ToSlash(target.outputPath()); path != "release/lexo-"+tt.name+tt.ext {
				t.Errorf("output path = %q", path)
			}
		})
	}
}

func TestStageVolume(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "volume")
	exe, icon := filepath.Join(dir, "binary"), filepath.Join(dir, "icon")
	for path, data := range map[string]string{exe: "binary", icon: "icon"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := stageVolume(root, exe, icon); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"Info.plist": string(infoPlist), "MacOS/lexo": "binary", "Resources/app.icns": "icon"} {
		file := filepath.Join(root, "Lexo.app", "Contents", path)
		data, err := os.ReadFile(file)
		if err != nil || string(data) != want {
			t.Fatalf("unexpected %s: %v", file, err)
		}
		if path == "MacOS/lexo" {
			info, err := os.Stat(file)
			if err != nil || info.Mode().Perm() != 0755 {
				t.Fatal("expected executable mode 0755")
			}
		}
	}
	if dest, err := os.Readlink(filepath.Join(root, "Applications")); err != nil || dest != "/Applications" {
		t.Fatalf("Applications link = %q, %v", dest, err)
	}
}

func TestBuildImageWithoutHdiutil(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "Lexo.app")
	if err := os.Mkdir(app, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "sample"), []byte("sample"), 0644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "Lexo.dmg")
	t.Setenv("PATH", "")
	if err := buildImage(app, output); err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(image) < 512 || string(image[len(image)-512:len(image)-508]) != "koly" {
		t.Fatal("missing UDIF trailer")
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
