package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSupportedFormats(t *testing.T) {
	// 7z a -t7z -mtm=off -mta=off -mtc=off sample.7z data.txt
	seven, err := base64.StdEncoding.DecodeString("N3q8ryccAASqud/4CwAAAAAAAABOAAAAAAAAAIocIQQBAAZmaXh0dXJlAAEEBgABCQsABwsBAAEhIQEADAcACAoB7kDlBQAABQEZDAAAAAAAAAAAAAAAABETAGQAYQB0AGEALgB0AHgAdAAAABkAFQYBACAAAAAAAA==")
	must(t, err)
	tarball := makeTar(t, "")
	for name, data := range map[string]string{
		"update.7z": string(seven), "7z-sfx.exe": "MZstub" + string(seven),
		"zip-sfx.exe": "MZstub" + zipped(t, map[string]string{"data.txt": "fixture"}),
		"update.tgz":  tarball, "update.tar.gz": tarball,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.write(incoming+"/"+name, data)
			must(t, f.run())
			f.expect("data.txt", "fixture")
		})
	}
}

func makeTar(t *testing.T, link string) string {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	must(t, tw.WriteHeader(&tar.Header{Name: "./", Mode: 0755, Typeflag: tar.TypeDir}))
	must(t, tw.WriteHeader(&tar.Header{Name: "./data.txt", Size: 7, Mode: 0755, Typeflag: tar.TypeReg}))
	_, err := io.WriteString(tw, "fixture")
	must(t, err)
	if link != "" {
		must(t, tw.WriteHeader(&tar.Header{Name: "./dir/link", Linkname: link, Typeflag: tar.TypeSymlink}))
	}
	must(t, tw.Close())
	must(t, gz.Close())
	return b.String()
}

func TestTarValidation(t *testing.T) {
	data := makeTar(t, "")
	for _, bad := range []string{data[:len(data)-4], makeTar(t, "../../outside"), makeTar(t, "/absolute")} {
		f := newFixture(t)
		f.write(incoming+"/update.tar.gz", bad)
		if f.run() == nil {
			t.Fatal("invalid tar accepted")
		}
		f.missing("data.txt")
	}
}

func TestUnixModesAndLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires Unix permissions")
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, item := range []struct {
		name, content string
		mode          os.FileMode
	}{
		{"data.txt", "fixture", 0755}, {"dir/link", "../data.txt", os.ModeSymlink | 0777},
	} {
		h := zip.FileHeader{Name: item.name}
		h.SetMode(item.mode)
		w, err := zw.CreateHeader(&h)
		must(t, err)
		_, err = io.WriteString(w, item.content)
		must(t, err)
	}
	must(t, zw.Close())
	for name, data := range map[string]string{"update.zip": b.String(), "update.tgz": makeTar(t, "../data.txt")} {
		f := newFixture(t)
		f.write(incoming+"/"+name, data)
		must(t, f.run())
		target, err := f.Readlink("dir/link")
		must(t, err)
		info, err := f.Stat("data.txt")
		must(t, err)
		if target != "../data.txt" || info.Mode()&0111 == 0 {
			t.Fatal(target, info.Mode())
		}
		must(t, f.Symlink("config", "redirect"))
		f.write(incoming+"/bad.zip", zipped(t, map[string]string{"redirect/local.json": "bad"}))
		if f.run() == nil {
			t.Fatal("followed destination link")
		}
		f.expect("config/local.json", "keep")
	}
}

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	self := filepath.Join(dir, "MFWUpdater1", "MFWUpdater")
	opts, err := parse([]string{"--parent-pid", "123", "--parent-create-time", "123.5", "--direct-run", "--startup-executable-name", "FOS.exe", "--mfw-exe-path", filepath.Join(dir, "FOS.exe")})
	must(t, err)
	if opts.created != 123.5 || opts.pid != 123 || !opts.direct {
		t.Fatal(opts)
	}
	if runtime.GOOS != "darwin" {
		for _, o := range []options{opts, {startup: "FOS.exe"}} {
			l, err := locate(o, self)
			must(t, err)
			if l.dir != dir || l.entry != "FOS.exe" {
				t.Fatal(l)
			}
		}
	}
	l, err := locate(options{exe: filepath.Join(dir, "FOS.app", "Contents", "MacOS", "FOS")}, self)
	must(t, err)
	if l.dir != dir || l.entry != "FOS.app/Contents/MacOS/FOS" {
		t.Fatal(l)
	}
	for _, arg := range []string{"--parent-pid=-1", "--wait-poll=0", "--shutdown-timeout=NaN"} {
		if _, err := parse([]string{arg}); err == nil {
			t.Fatal("accepted", arg)
		}
	}
	must(t, generate(dir))
	files, err := os.ReadDir(dir)
	must(t, err)
	if len(files) != 4 {
		t.Fatal(files)
	}
}
