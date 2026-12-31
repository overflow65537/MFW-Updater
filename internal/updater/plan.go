package updater

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

func manifest(root *os.Root, base string) ([]string, error) {
	file := path.Join(base, "file_list.txt")
	data, err := root.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var names []string
	for line := range strings.SplitSeq(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, err := relative(line)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if !seen[name] && !protected(name) {
			names = append(names, name)
			seen[name] = true
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s 为空", file)
	}
	return names, nil
}

func changesFile(root *os.Root, base string) (string, error) {
	var found string
	for _, name := range []string{"changes.json", "change.json"} {
		file := path.Join(base, name)
		info, err := root.Lstat(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() || found != "" {
			return "", errors.New("无效或重复的增量清单")
		}
		found = file
	}
	return found, nil
}

func payloadBase(root *os.Root, entry string) (string, error) {
	dir := ready
	for {
		files, err := fs.ReadDir(root.FS(), dir)
		if err != nil {
			return "", err
		}
		if len(files) != 1 || !files[0].IsDir() || protected(files[0].Name()) || strings.HasSuffix(strings.ToLower(files[0].Name()), ".app") {
			return dir, nil
		}
		dir = path.Join(dir, files[0].Name())
		if regular(root, path.Join(dir, entry)) || regular(root, path.Join(dir, defaultName())) {
			return dir, nil
		}
	}
}

// addFiles merges individual files. A replacement tree is explicitly requested
// by the caller, never inferred from an ordinary directory in the archive.
func (p *plan) addFiles(root *os.Root, base string, visit func(string, fs.DirEntry) (string, bool, error)) error {
	return fs.WalkDir(root.FS(), base, func(src string, item fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if src == base {
			return nil
		}
		rel := strings.TrimPrefix(src, base+"/")
		dst, skip, err := visit(rel, item)
		if err != nil {
			return err
		}
		if skip {
			if item.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if item.IsDir() {
			return nil
		}
		if item.Type()&fs.ModeSymlink != 0 {
			target, err := root.Readlink(src)
			if err != nil {
				return err
			}
			if !linkWithin(rel, target) || protected(path.Join(path.Dir(rel), target)) {
				return fmt.Errorf("无效安装链接 %s", rel)
			}
		}
		p.replace(src, dst)
		return nil
	})
}

func makePlan(root *os.Root, m metadata, entry string) (*plan, error) {
	p := &plan{entry: entry}
	if m.Source == "github" && m.Mode == "hotfix" {
		return p.github(root, m.Version)
	}
	full := m.Mode == "full" && (m.Source == "github" || m.Source == "mirror")
	patch := m.Source == "mirror" && m.Mode == "hotfix"
	base := ready
	var err error
	if full || patch {
		base, err = payloadBase(root, entry)
		if err != nil {
			return nil, err
		}
	}
	changes, err := changesFile(root, base)
	if err != nil {
		return nil, err
	}
	if patch && changes == "" {
		return nil, errors.New("缺少 Mirror 增量清单")
	}
	if changes != "" && m.Source == "mirror" {
		full = false
		patch = true
	}
	if full && changes != "" {
		return nil, errors.New("全量包含有增量清单")
	}

	app, _, isApp := strings.Cut(entry, "/")
	var sourceApp, sourceEntry string
	if isApp && !patch {
		sourceApp, sourceEntry, err = findApp(root, base, app)
		if err != nil {
			return nil, err
		}
		if sourceApp != "" {
			p.entry = app + strings.TrimPrefix(sourceEntry, sourceApp)
			if err := executable(root, path.Join(base, sourceEntry)); err != nil {
				return nil, err
			}
			p.replaceTree(path.Join(base, sourceApp), app)
		} else if full {
			return nil, errors.New("全量包中没有可用的 .app")
		}
	} else if !isApp {
		for _, name := range []string{entry, defaultName()} {
			if regular(root, path.Join(base, name)) {
				sourceEntry = name
				break
			}
		}
		if sourceEntry == "" && full {
			return nil, fmt.Errorf("全量包缺少启动文件 %s", entry)
		}
	}
	// Some downstream builds rename MFW.exe after generating file_list.txt.
	mapName := func(name string) string {
		if !isApp && name == defaultName() {
			return entry
		}
		if isApp && strings.HasPrefix(name, "MFW.app/") {
			return app + strings.TrimPrefix(name, "MFW.app")
		}
		if isApp && sourceApp != "" && strings.HasPrefix(name, sourceApp+"/") {
			return app + strings.TrimPrefix(name, sourceApp)
		}
		return name
	}
	var cleanOld bool
	if full {
		list, err := manifest(root, base)
		if err != nil {
			return nil, err
		}
		cleanOld = len(list) > 0
		for _, name := range list {
			if name == defaultName() && !isApp {
				name = sourceEntry
			}
			if isApp && strings.HasPrefix(name, "MFW.app/") {
				name = sourceApp + strings.TrimPrefix(name, "MFW.app")
			}
			if info, err := root.Lstat(path.Join(base, name)); err != nil || info.IsDir() {
				return nil, fmt.Errorf("更新包缺少清单文件 %s", name)
			}
		}
	}
	installed := map[string]bool{}
	err = p.addFiles(root, base, func(rel string, item fs.DirEntry) (string, bool, error) {
		if protected(rel) || rel == sourceApp || (patch && path.Join(base, rel) == changes) {
			return "", true, nil
		}
		dst := mapName(rel)
		if !item.IsDir() {
			if dst == p.entry || dst == "run-mfw.sh" || dst == "MFWUpdater/MFWUpdater" {
				if err := executable(root, path.Join(base, rel)); err != nil {
					return "", false, err
				}
			}
			installed[strings.ToLower(dst)] = true
		}
		return dst, false, nil
	})
	if err != nil {
		return nil, err
	}

	if cleanOld {
		old, err := manifest(root, ".")
		if err != nil {
			return nil, err
		}
		for _, name := range old {
			dst := mapName(name)
			if installed[strings.ToLower(dst)] || (isApp && strings.HasPrefix(dst, app+"/")) {
				continue
			}
			if _, err := root.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
				continue
			}
			p.replace("", dst)
		}
	}
	if patch {
		if err := p.mirror(root, changes, installed, mapName); err != nil {
			return nil, err
		}
	}
	if len(p.changes) == 0 {
		return nil, errors.New("包中没有可安装的内容")
	}
	return p, nil
}

func (p *plan) mirror(root *os.Root, name string, installed map[string]bool, mapName func(string) string) error {
	data, err := root.ReadFile(name)
	if err != nil {
		return err
	}
	var changes struct {
		Deleted  []string `json:"deleted"`
		Modified []string `json:"modified"`
		Added    []string `json:"added"`
	}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\ufeff")), &changes); err != nil {
		return err
	}
	if changes.Deleted == nil && changes.Modified == nil && changes.Added == nil {
		return errors.New("无法识别增量清单")
	}
	for _, raw := range append(changes.Modified, changes.Added...) {
		file, err := relative(raw)
		if err != nil {
			return err
		}
		if !protected(file) && !installed[strings.ToLower(mapName(file))] {
			return fmt.Errorf("增量包缺少替换文件 %s", file)
		}
	}
	for _, raw := range changes.Deleted {
		file, err := relative(raw)
		if err != nil {
			return err
		}
		file = mapName(file)
		if protected(file) {
			continue
		}
		if installed[strings.ToLower(file)] || file == p.entry || strings.HasPrefix(p.entry, file+"/") {
			return fmt.Errorf("增量删除项冲突 %s", file)
		}
		p.replaceTree("", file)
	}
	return nil
}
