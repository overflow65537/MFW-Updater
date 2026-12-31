package updater

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	*testing.T
	*os.Root
	layout
	o        options
	launched int
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) *fixture {
	dir := filepath.Join(t.TempDir(), "CFA 测试")
	must(t, os.Mkdir(dir, 0755))
	root, err := os.OpenRoot(dir)
	must(t, err)
	t.Cleanup(func() { root.Close() })
	f := &fixture{T: t, Root: root, layout: layout{dir, "FOS.exe"}, o: options{timeout: time.Second, poll: time.Millisecond, direct: true}}
	f.write(f.entry, "old")
	f.write("config/local.json", "keep")
	f.write("bundle/项目/user", "keep")
	f.write("MFWUpdater1/running", "keep")
	return f
}

func (f *fixture) write(name, data string) {
	f.Helper()
	must(f.T, f.MkdirAll(path.Dir(name), 0755))
	must(f.T, f.WriteFile(name, []byte(data), 0644))
}

func (f *fixture) expect(name, data string) {
	f.Helper()
	value, err := f.ReadFile(name)
	if err != nil || string(value) != data {
		f.Fatalf("%q: got %q (%v), want %q", name, value, err, data)
	}
}

func (f *fixture) missing(name string) {
	f.Helper()
	if _, err := f.Lstat(name); !errors.Is(err, fs.ErrNotExist) {
		f.Fatalf("expected %s absent: %v", name, err)
	}
}

func zipped(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		must(t, err)
		_, err = io.WriteString(w, data)
		must(t, err)
	}
	must(t, writer.Close())
	return buf.String()
}

func (f *fixture) stage(source, mode string, files map[string]string) {
	f.Helper()
	f.write(incoming+"/update.zip", zipped(f.T, files))
	must(f.T, writeJSON(f.Root, metaFile, metadata{Source: source, Mode: mode, Name: "update.zip", Version: "v2"}))
}

func (f *fixture) launch(dir, entry string, direct bool) error {
	f.Helper()
	if dir != f.dir || direct != f.o.direct || entry != f.entry {
		f.Fatalf("unexpected launch %s %s %v", dir, entry, direct)
	}
	// A new CFA process must be able to acquire the same lock immediately.
	lock, err := waitForExit(f.o, filepath.Join(dir, entry))
	must(f.T, err)
	lock.Close()
	f.launched++
	return nil
}
func (f *fixture) run() error { return run(f.o, f.layout, f.launch) }

func TestFullAndRecovery(t *testing.T) {
	for _, name := range []string{defaultName(), "FOS.exe"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write("lib/extra", "mine")
			f.write("lib/old", "old")
			f.write("file_list.txt", "./lib/old\n./config/local.json\n./bundle/项目/user\n")
			f.stage("github", "full", map[string]string{
				name: "new", "file_list.txt": "./" + defaultName() + "\n./lib\\new\n./file_list.txt\n./file_list.txt",
				"lib/new": "new", "MFWUpdater/MFWUpdater": "new", "bundle/项目/user": "bad",
				"config/local.json": "bad", "MFWUpdater1/running": "bad", "update/data": "bad", "debug/extra": "bad",
			})
			must(t, f.run())
			f.expect("lib/extra", "mine")
			f.expect("lib/new", "new")
			f.missing("lib/old")
			f.missing("update/data")
			f.missing("debug/extra")
			f.missing(metaFile)
			f.missing(work)
			f.expect(f.entry, "new")
			f.expect("MFWUpdater1/running", "keep")
			f.expect("bundle/项目/user", "keep")
			f.expect("config/local.json", "keep")
			f.write(f.entry, "broken")
			f.o.recovering = true
			must(t, f.run())
			f.expect(f.entry, "new")
			if f.launched != 2 || !regular(f.Root, archives+"/update.zip.metadata.json") {
				t.Fatal("recovery failed")
			}
		})
	}
}

func TestRefuseIncompleteFull(t *testing.T) {
	for _, input := range []map[string]string{
		{"data": "unrelated"},
		{defaultName(): "new", "file_list.txt": "missing.dll"},
		{defaultName(): "new", "../bad": "bad"},
		{defaultName(): "new", "file_list.txt": "../outside"},
		{defaultName(): "new", "file_list.txt": "./config/only"},
		{},
	} {
		f := newFixture(t)
		f.stage("github", "full", input)
		if err := f.run(); err == nil {
			t.Fatal("expected failure")
		}
		f.expect(f.entry, "old")
		f.missing(work)
		f.missing("data")
		if f.launched != 1 || !regular(f.Root, "update/update_error.json") || !regular(f.Root, "update/failed/update.zip") {
			t.Fatal("missing failure handling")
		}
	}
}

func TestDamagedMemberAborts(t *testing.T) {
	f := newFixture(t)
	f.stage("github", "full", map[string]string{defaultName(): "new", "lib": "corrupt-me"})
	data, err := f.ReadFile(incoming + "/update.zip")
	must(t, err)
	f.write(incoming+"/update.zip", strings.Replace(string(data), "corrupt-me", "CORRUPT-ME", 1))
	if err := f.run(); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("unexpected result %v", err)
	}
	f.expect(f.entry, "old")
	f.missing("lib")
}

func TestMirror(t *testing.T) {
	for _, mode := range []string{"hotfix", "full"} {
		f := newFixture(t)
		f.write("obsolete", "remove")
		f.write("lib", "old")
		f.stage("mirror", mode, map[string]string{
			"changes.json": `{"modified":["lib"],"deleted":["obsolete","bundle","config/local.json"]}`, "lib": "new",
		})
		must(t, f.run())
		f.missing("changes.json")
		f.expect("lib", "new")
		f.expect(f.entry, "old")
		f.expect("config/local.json", "keep")
		f.expect("bundle/项目/user", "keep")
		f.missing("obsolete")
	}
}

func TestInvalidMirror(t *testing.T) {
	for _, list := range []string{`{"deleted":["..\\escape"]}`, `{"modified":["missing"]}`, `{"deleted":["FOS.exe"]}`, `{}`} {
		f := newFixture(t)
		f.stage("mirror", "hotfix", map[string]string{"change.json": list, "side": "new"})
		if f.run() == nil {
			t.Fatal("accepted", list)
		}
		f.missing("side")
		f.expect(f.entry, "old")
	}
}

func TestRollbackAllChanges(t *testing.T) {
	f := newFixture(t)
	f.write("old", "original")
	f.write("lib", "original")
	f.write(ready+"/lib", "changed")
	f.write(ready+"/extra", "added")
	f.write("app/Contents/entry", "old")
	f.write(ready+"/MFW.app/Contents/entry", "new")
	// Simulate a failure at final verification, after every move has succeeded.
	p := plan{entry: "missing"}
	p.replaceTree(ready+"/MFW.app", "app")
	p.replace("", "old")
	p.replace(ready+"/lib", "lib")
	p.replace(ready+"/extra", "new/extra")
	if err := p.commit(f.Root); err == nil || errors.Is(err, recoveryRequired) || !strings.Contains(err.Error(), "安装后") {
		t.Fatal(err)
	}
	f.expect("app/Contents/entry", "old")
	f.expect("old", "original")
	f.expect("lib", "original")
	f.missing("new")
}

func TestMoveFailureRestoresAlreadyDeletedAndReplacedFiles(t *testing.T) {
	f := newFixture(t)
	f.write("lib/file", "original")
	f.write("obsolete", "old")
	f.write(ready+"/new", "replacement")
	p := plan{entry: f.entry}
	p.replace("", "obsolete")
	p.replace(ready+"/new", "lib/file")
	// The first move consumes the source. The second one fails after the
	// old executable has been backed up and must restore it as well.
	p.replace(ready+"/new", f.entry)
	if err := p.commit(f.Root); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, recoveryRequired) {
		t.Fatalf("expected recoverable move failure, got %v", err)
	}
	f.expect(f.entry, "old")
	f.expect("lib/file", "original")
	f.expect("obsolete", "old")
	f.expect(ready+"/new", "replacement")
}

func TestMissingManifestOnlyOverlays(t *testing.T) {
	f := newFixture(t)
	f.write("file_list.txt", "./lib/old")
	f.write("lib/old", "keep")
	f.stage("github", "full", map[string]string{defaultName(): "updated"})
	must(t, f.run())
	f.expect("lib/old", "keep")
	f.expect(f.entry, "updated")
}

func TestProtectedDirectoryCannotBeUsedAsWrapper(t *testing.T) {
	f := newFixture(t)
	f.stage("github", "full", map[string]string{"bundle/example/" + defaultName(): "bad"})
	if err := f.run(); err == nil {
		t.Fatal("accepted nested bundle as full package")
	}
	f.expect(f.entry, "old")
}

func TestMacApplication(t *testing.T) {
	f := newFixture(t)
	f.entry = "FOS.app/Contents/MacOS/FOS"
	f.write(f.entry, "old")
	f.write("FOS.app/obsolete", "old")
	f.write("resource/user", "keep")
	f.stage("github", "full", map[string]string{
		"package/MFW.app/Contents/Info.plist": "plist",
		"package/MFW.app/Contents/MacOS/MFW":  "new",
		"package/resource/extra":              "new",
	})
	installed := f.layout
	f.entry = "FOS.app/Contents/MacOS/MFW"
	must(t, run(f.o, installed, f.launch))
	f.expect("resource/user", "keep")
	f.expect("resource/extra", "new")
	f.missing("FOS.app/obsolete")
	f.expect(f.entry, "new")
	f.stage("github", "full", map[string]string{"MFW.app/Contents/Info.plist": "plist"})
	if f.run() == nil {
		t.Fatal("accepted incomplete app")
	}
	f.expect(f.entry, "new")
}

func TestGithubLegacy(t *testing.T) {
	f := newFixture(t)
	f.write("interface.json", `{"name":"demo"}`)
	f.write("bundle/demo/interface.jsonc", `{/*jsonc*/"name":"demo","resource":[{"path":["./resource"]}]}`)
	f.write("bundle/demo/resource/pipeline/old", "old")
	f.write("bundle/demo/resource/user", "keep")
	f.stage("github", "hotfix", map[string]string{
		"repo/assets/interface.json":        `{"name":"demo"}`,
		"repo/assets/CFA_setting.json":      `{"embedded":true}`,
		"repo/assets/resource/pipeline/new": "new", "repo/agent/program": "binary",
	})
	must(t, f.run())
	f.expect("bundle/demo/agent/program", "binary")
	f.missing("bundle/demo/resource/pipeline/old")
	f.expect("bundle/demo/resource/user", "keep")
	_, doc, err := readInterface(f.Root, "bundle/demo")
	must(t, err)
	if doc["version"] != "v2" || doc["agent"].(map[string]any)["embedded"] != true {
		t.Fatal(doc)
	}
}

func TestNoFallbackOnInvalidMetadata(t *testing.T) {
	for _, m := range []string{`{`, `{"source":"local","mode":"full","package_name":"missing.zip"}`,
		`{"source":"local","mode":"full","package_name":"../escape.zip"}`,
		`{"source":"github","mode":"full","package_name":"update.zip","attempts":2}`} {
		f := newFixture(t)
		f.stage("local", "full", map[string]string{f.entry: "bad"})
		f.write(metaFile, m)
		if f.run() == nil {
			t.Fatal("accepted", m)
		}
		f.expect(f.entry, "old")
	}
}

func TestLocalAndNoPackage(t *testing.T) {
	f := newFixture(t)
	must(t, f.run())
	f.stage("local", "full", map[string]string{"patch": "data"})
	must(t, f.run())
	f.expect("patch", "data")
	f.write(incoming+"/update.zip", zipped(t, map[string]string{"patch": "second"}))
	must(t, f.run())
	f.expect("patch", "second")
	if !regular(f.Root, archives+"/1_update.zip") || f.launched != 3 {
		t.Fatal("did not preserve both backups")
	}
}

func TestLockAndWait(t *testing.T) {
	f := newFixture(t)
	f.stage("local", "full", map[string]string{"patch": "data"})
	f.o.timeout = time.Millisecond * 20
	lock, err := waitForExit(f.o, filepath.Join(f.dir, f.entry))
	must(t, err)
	if f.run() == nil {
		t.Fatal("did not wait for lock")
	}
	must(t, lock.Close())
	f.o.pid = os.Getpid()
	if f.run() == nil {
		t.Fatal("did not wait for parent")
	}
	if f.launched != 0 {
		t.Fatal("started duplicate instance")
	}
	f.missing("patch")
	f.o.created = 1
	must(t, f.run())
	f.expect("patch", "data")
}

func TestRestartFailureAndInterruptedWork(t *testing.T) {
	f := newFixture(t)
	err := run(f.o, f.layout, func(string, string, bool) error { return errors.New("failed to start") })
	if err == nil {
		t.Fatal("ignored restart failure")
	}
	var result map[string]any
	data, err := f.ReadFile("update/update_error.json")
	must(t, err)
	must(t, json.Unmarshal(data, &result))
	if !strings.Contains(result["error"].(string), "failed to start") || result["timestamp"] == nil {
		t.Fatal(result)
	}
	f.write(backup+"/old", "keep")
	if !errors.Is(f.run(), recoveryRequired) || f.launched != 0 {
		t.Fatal("ignored interrupted transaction")
	}
	f.expect(backup+"/old", "keep")
}

func TestReleaseFixture(t *testing.T) {
	archive := os.Getenv("CFA_TEST_ARCHIVE")
	if archive == "" {
		t.Skip("optional local distribution")
	}
	f := newFixture(t)
	input, err := os.Open(archive)
	must(t, err)
	defer input.Close()
	must(t, f.MkdirAll(incoming, 0755))
	output, err := f.Create(incoming + "/update.zip")
	must(t, err)
	_, err = io.Copy(output, input)
	must(t, err)
	must(t, output.Close())
	if name := os.Getenv("CFA_TEST_ENTRY"); name != "" {
		f.entry = name
	}
	must(t, writeJSON(f.Root, metaFile, metadata{Source: "github", Mode: "full", Name: "update.zip"}))
	next, err := update(f.Root, f.entry, false, log.New(os.Stdout, "", 0))
	must(t, err)
	if next != f.entry || !regular(f.Root, "MFWUpdater/MFWUpdater.exe") {
		t.Fatal(next)
	}
	f.expect("bundle/项目/user", "keep")
	f.expect("config/local.json", "keep")
}
