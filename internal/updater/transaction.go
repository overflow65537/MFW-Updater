package updater

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

const (
	work   = "update/.install"
	ready  = work + "/ready"
	backup = work + "/previous"
)

var recoveryRequired = errors.New("安装未完成，请保留 " + work + " 并检查备份和日志")

type change struct {
	from string // Empty for a deletion. All names are relative to the installation root.
	to   string
	tree bool // Only explicitly managed trees (.app, pipeline, agent or Mirror deletions).
}

type plan struct {
	changes []change
	entry   string
}

func (p *plan) replace(from, to string) {
	p.changes = append(p.changes, change{from: from, to: to})
}

func (p *plan) replaceTree(from, to string) {
	p.changes = append(p.changes, change{from: from, to: to, tree: true})
}

// Never traverse an existing link in the destination, even when it points
// inside the installation (such as a link to config or bundle).
func checkParents(root *os.Root, name string) error {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		info, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("目标父目录不安全 %s", dir)
		}
	}
	return nil
}

// Recheck links relative to the tree being moved. An enclosing packaging
// directory may no longer exist at the destination.
func validateTree(root *os.Root, name string) error {
	tree, err := root.OpenRoot(name)
	if err != nil {
		return err
	}
	defer tree.Close()
	return fs.WalkDir(tree.FS(), ".", func(file string, item fs.DirEntry, err error) error {
		if err != nil || item.Type()&fs.ModeSymlink == 0 {
			return err
		}
		_, err = tree.Stat(file)
		return err
	})
}

func (p *plan) validate(root *os.Root) error {
	names := make(map[string]bool)
	for _, c := range p.changes {
		key := strings.ToLower(c.to)
		if clean, err := relative(c.to); err != nil || clean != c.to || names[key] {
			return fmt.Errorf("非法或重复的安装目标 %q", c.to)
		}
		names[key] = true
		if err := checkParents(root, c.to); err != nil {
			return err
		}
		info, err := root.Lstat(c.to)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil && info.IsDir() && !c.tree {
			return fmt.Errorf("拒绝将目录当作普通文件替换 %s", c.to)
		}
		if c.from != "" {
			if err := checkParents(root, c.from); err != nil {
				return err
			}
			if _, err := root.Lstat(c.from); err != nil {
				return err
			}
			if c.tree {
				if err := validateTree(root, c.from); err != nil {
					return err
				}
			}
		}
	}
	for key := range names {
		for parent := path.Dir(key); parent != "."; parent = path.Dir(parent) {
			if names[parent] {
				return fmt.Errorf("安装目标冲突 %s 和 %s", key, parent)
			}
		}
	}
	return nil
}

type applied struct {
	change
	saved, installed bool
}

type transaction struct {
	root    *os.Root
	history []applied
	created []string
}

func (t *transaction) mkdir(dir string) error {
	if dir == "." {
		return nil
	}
	if _, err := t.root.Lstat(dir); err == nil {
		return nil
	}
	if err := t.mkdir(path.Dir(dir)); err != nil {
		return err
	}
	if err := t.root.Mkdir(dir, 0755); err != nil {
		return err
	}
	t.created = append(t.created, dir)
	return nil
}

func (t *transaction) apply(c change) error {
	t.history = append(t.history, applied{change: c})
	a := &t.history[len(t.history)-1]
	if _, err := t.root.Lstat(c.to); err == nil {
		saved := path.Join(backup, c.to)
		if err := t.root.MkdirAll(path.Dir(saved), 0700); err != nil {
			return err
		}
		if err := t.root.Rename(c.to, saved); err != nil {
			return err
		}
		a.saved = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if c.from != "" {
		if err := t.mkdir(path.Dir(c.to)); err != nil {
			return err
		}
		if err := t.root.Rename(c.from, c.to); err != nil {
			return err
		}
		a.installed = true
	}
	return nil
}

func (t *transaction) rollback() error {
	var result error
	for i := len(t.history) - 1; i >= 0; i-- {
		item := t.history[i]
		if item.installed {
			if err := t.root.Rename(item.to, item.from); err != nil {
				result = errors.Join(result, err)
				continue
			}
		}
		if item.saved {
			result = errors.Join(result, t.root.Rename(path.Join(backup, item.to), item.to))
		}
	}
	for i := len(t.created) - 1; i >= 0; i-- {
		result = errors.Join(result, t.root.Remove(t.created[i]))
	}
	return result
}

func (p *plan) commit(root *os.Root) (err error) {
	if err = p.validate(root); err != nil {
		return err
	}
	t := transaction{root: root}
	defer func() {
		if err != nil {
			if rollbackErr := t.rollback(); rollbackErr != nil {
				err = errors.Join(err, recoveryRequired, rollbackErr)
			}
		}
	}()
	for _, c := range p.changes {
		if err = t.apply(c); err != nil {
			return fmt.Errorf("安装 %s: %w", c.to, err)
		}
	}
	if !regular(root, p.entry) || checkParents(root, p.entry) != nil {
		return fmt.Errorf("安装后未找到 CFA 入口 %s", p.entry)
	}
	return nil
}
