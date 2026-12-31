// SPDX-License-Identifier: MIT
package main

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The fixture installs a copy of this test binary as CFA. A restart must
// reach the new entry, use the install root as cwd, and forward only --direct-run.
func TestMain(m *testing.M) {
	if os.Getenv("MFW_TEST_CFA") == "1" {
		result := filepath.Base(os.Args[0]) + "\n" + strings.Join(os.Args[1:], "\n")
		if err := os.WriteFile("restart.txt", []byte(result), 0600); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestUpdaterCLI(t *testing.T) {
	root := filepath.Join(t.TempDir(), "CFA 测试")
	runner := filepath.Join(root, "MFWUpdater1")
	incoming := filepath.Join(root, "update", "new_version")
	check(t, os.MkdirAll(runner, 0755))
	check(t, os.MkdirAll(incoming, 0755))

	exe, original, packaged := "MFWUpdater", "FOS", "MFW"
	switch runtime.GOOS {
	case "windows":
		exe, original, packaged = "MFWUpdater.exe", "FOS.exe", "MFW.exe"
	case "darwin":
		original, packaged = "FOS.app/Contents/MacOS/FOS", "MFW.app/Contents/MacOS/MFW"
	}
	updater := filepath.Join(runner, exe)
	expected := "dev"
	// Install CI supplies the executable extracted from the asset being uploaded.
	if binary := os.Getenv("MFW_TEST_UPDATER"); binary != "" {
		expected = os.Getenv("MFW_TEST_VERSION")
		info, err := os.Stat(binary)
		check(t, err)
		if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
			t.Fatal("packaged updater is missing executable permissions")
		}
		data, err := os.ReadFile(binary)
		check(t, err)
		check(t, os.WriteFile(updater, data, 0755))
	} else {
		if out, err := exec.Command("go", "build", "-o", updater, ".").CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, updater, "--version").CombinedOutput()
	if err != nil || expected == "" || strings.TrimSpace(string(out)) != expected {
		t.Fatalf("version: got %q (%v), want %q", out, err, expected)
	}

	anchor := filepath.Join(root, original)
	check(t, os.MkdirAll(filepath.Dir(anchor), 0755))
	check(t, os.WriteFile(anchor, []byte("old"), 0644))
	check(t, os.WriteFile(filepath.Join(incoming, "update_metadata.json"),
		[]byte(`{"source":"github","mode":"full","package_name":"update.zip","attempts":0}`), 0600))
	archive, err := os.Create(filepath.Join(incoming, "update.zip"))
	check(t, err)
	z := zip.NewWriter(archive)
	if runtime.GOOS == "darwin" {
		w, err := z.Create("MFW.app/Contents/Info.plist")
		check(t, err)
		_, err = io.WriteString(w, "<plist/>")
		check(t, err)
	}
	self, err := os.Executable()
	check(t, err)
	probe, err := os.Open(self)
	check(t, err)
	w, err := z.CreateHeader(&zip.FileHeader{Name: packaged, Method: zip.Store})
	check(t, err)
	_, err = io.Copy(w, probe)
	check(t, err)
	check(t, probe.Close())
	check(t, z.Close())
	check(t, archive.Close())

	cmd := exec.CommandContext(ctx, updater, "-update", "--mfw-exe-path", anchor,
		"--startup-executable-name", filepath.Base(anchor), "--direct-run")
	cmd.Dir = runner
	cmd.Env = append(os.Environ(), "MFW_TEST_CFA=1")
	out, err = cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("update: %v\n%s", err, out)
	}
	want := filepath.Base(original)
	if runtime.GOOS == "darwin" {
		want = "MFW"
	}
	want += "\n--direct-run"
	for {
		data, err := os.ReadFile(filepath.Join(root, "restart.txt"))
		if err == nil && len(data) != 0 {
			if string(data) != want {
				t.Fatalf("restart: got %q, want %q", data, want)
			}
			break
		}
		select {
		case <-ctx.Done():
			t.Fatalf("CFA did not restart in the install root: %v\n%s", err, out)
		case <-time.After(20 * time.Millisecond):
		}
	}
	for _, name := range []string{"debug/updater.log", "update/update_back/update.zip", "update/update_back/update.zip.metadata.json"} {
		if info, err := os.Stat(filepath.Join(root, name)); err != nil || info.Size() == 0 {
			t.Errorf("missing or empty %s (%v)", name, err)
		}
	}
}
