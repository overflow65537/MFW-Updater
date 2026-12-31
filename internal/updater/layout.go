package updater

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

type layout struct {
	dir, entry string
}

func defaultName() string {
	if runtime.GOOS == "windows" {
		return "MFW.exe"
	}
	return "MFW"
}

func regular(root *os.Root, name string) bool {
	f, err := root.Lstat(name)
	return err == nil && f.Mode().IsRegular() && f.Size() > 0
}

func protected(name string) bool {
	first, _, _ := strings.Cut(strings.ToLower(name), "/")
	switch first {
	case "config", "debug", "update", "bundle", "mfwupdater1", "mfwupdater1.exe":
		return true
	}
	return false
}

func singleName(s string) bool {
	name, err := relative(s)
	return err == nil && s == name && path.Base(name) == name
}

func locate(o options, self string) (layout, error) {
	dir := filepath.Dir(self)
	if strings.EqualFold(filepath.Base(dir), "MFWUpdater") || strings.EqualFold(filepath.Base(dir), "MFWUpdater1") {
		dir = filepath.Dir(dir)
	}
	entry := o.startup
	if o.exe != "" {
		exe, err := filepath.Abs(o.exe)
		if err != nil {
			return layout{}, err
		}
		dir, entry = filepath.Dir(exe), filepath.Base(exe)
		if filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
			app := filepath.Dir(filepath.Dir(dir))
			if strings.EqualFold(filepath.Ext(app), ".app") {
				return layout{filepath.Dir(app), path.Join(filepath.Base(app), "Contents/MacOS", entry)}, nil
			}
		}
		if strings.EqualFold(filepath.Ext(entry), ".app") {
			entry = ""
		}
	}
	if runtime.GOOS == "darwin" {
		root, err := os.OpenRoot(dir)
		if err != nil {
			return layout{}, err
		}
		defer root.Close()
		_, entry, err = findApp(root, ".", filepath.Base(o.exe))
		if err != nil {
			return layout{}, err
		}
		if entry == "" {
			return layout{}, errors.New("未找到可启动的 .app")
		}
		return layout{dir, entry}, nil
	}
	if entry == "" {
		entry = defaultName()
	}
	if !singleName(entry) || protected(entry) {
		return layout{}, fmt.Errorf("无效入口 %s", entry)
	}
	return layout{dir, entry}, nil
}

// findApp considers siblings only. Nested helper apps must not become the CFA entry.
func findApp(root *os.Root, base, preferred string) (string, string, error) {
	entries, err := fs.ReadDir(root.FS(), base)
	if err != nil {
		return "", "", err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && strings.EqualFold(path.Ext(e.Name()), ".app") {
			if strings.EqualFold(e.Name(), preferred) {
				names = []string{e.Name()}
				break
			}
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "", "", nil
	}
	if len(names) != 1 {
		return "", "", errors.New("存在多个候选应用，无法确定入口")
	}
	app := names[0]
	contents := path.Join(base, app, "Contents")
	if !regular(root, path.Join(contents, "Info.plist")) {
		return "", "", errors.New("应用缺少 Info.plist")
	}
	mac := path.Join(contents, "MacOS")
	for _, name := range []string{strings.TrimSuffix(app, path.Ext(app)), "MFW"} {
		if regular(root, path.Join(mac, name)) {
			return app, path.Join(app, "Contents/MacOS", name), nil
		}
	}
	files, err := fs.ReadDir(root.FS(), mac)
	if err != nil {
		return "", "", err
	}
	var entry string
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".") || !regular(root, path.Join(mac, f.Name())) {
			continue
		}
		if entry != "" {
			return "", "", errors.New("应用入口不唯一")
		}
		entry = path.Join(app, "Contents/MacOS", f.Name())
	}
	if entry == "" {
		return "", "", errors.New("找不到应用入口")
	}
	return app, entry, nil
}

func executable(root *os.Root, name string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("无效可执行文件 %s", name)
	}
	return root.Chmod(name, info.Mode().Perm()|0111)
}
