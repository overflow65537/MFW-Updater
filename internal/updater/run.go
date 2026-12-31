package updater

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"time"
)

func ensureDir(root *os.Root, dir string) error {
	if err := checkParents(root, dir+"/_"); err != nil {
		return err
	}
	return root.MkdirAll(dir, 0755)
}

func install(root *os.Root, j pending, entry string, logger *log.Logger) (next string, err error) {
	if err = root.Mkdir(work, 0700); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return entry, recoveryRequired
		}
		return entry, err
	}
	defer func() {
		if !errors.Is(err, recoveryRequired) {
			if e := root.RemoveAll(work); e != nil {
				logger.Printf("清理工作区失败: %v", e)
			}
		}
	}()
	if err = root.Mkdir(ready, 0700); err != nil {
		return entry, err
	}
	dir, err := root.OpenRoot(ready)
	if err != nil {
		return entry, err
	}
	file, err := root.Open(j.file)
	if err != nil {
		dir.Close()
		return entry, err
	}
	logger.Printf("解包 %s，来源 %s，模式 %s，版本 %s", j.file, j.Source, j.Mode, j.Version)
	if err = errors.Join(unpack(file, dir), file.Close(), dir.Close()); err != nil {
		return entry, fmt.Errorf("解包失败: %w", err)
	}
	p, err := makePlan(root, j.metadata, entry)
	if err != nil {
		return entry, err
	}
	logger.Printf("准备安装 %d 项，入口 %s", len(p.changes), p.entry)
	if err = p.commit(root); err != nil {
		return entry, err
	}
	logger.Printf("安装已完成")
	return p.entry, nil
}

func update(root *os.Root, entry string, recovering bool, logger *log.Logger) (string, error) {
	if _, err := root.Lstat(work); err == nil {
		return entry, recoveryRequired
	} else if !errors.Is(err, fs.ErrNotExist) {
		return entry, err
	}
	for _, dir := range []string{incoming, archives} {
		if err := ensureDir(root, dir); err != nil {
			return entry, err
		}
	}
	job, err := selectPackage(root, recovering)
	if err != nil {
		return entry, err
	}
	if job.file == "" {
		logger.Print("没有可用更新包")
		return entry, nil
	}
	if !recovering && job.meta != "" {
		if job.Attempts >= 2 {
			return entry, errors.Join(errors.New("超过两次更新尝试"), job.store(root, false))
		}
		job.Attempts++
		if err = writeJSON(root, job.meta, job.metadata); err != nil {
			return entry, err
		}
	}
	next, err := install(root, job, entry, logger)
	if !recovering && !errors.Is(err, recoveryRequired) {
		if storeErr := job.store(root, err == nil); storeErr != nil {
			err = errors.Join(err, fmt.Errorf("移动更新包失败: %w", storeErr))
		}
	}
	return next, err
}

func restart(dir, entry string, direct bool) error {
	var args []string
	if direct {
		args = append(args, "--direct-run")
	}
	cmd := exec.Command(filepath.Join(dir, entry), args...)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

type launcher func(dir, entry string, direct bool) error

func openLog(root *os.Root) (*os.File, error) {
	const name = "debug/updater.log"
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return nil, errors.New("日志路径不是普通文件")
		}
		oldDate := info.ModTime().Local().Format(time.DateOnly)
		if oldDate < time.Now().Format(time.DateOnly) && root.Rename(name, name+"."+oldDate) == nil {
			files, _ := fs.Glob(root.FS(), name+".????-??-??")
			for len(files) > 3 {
				if _, err := time.Parse(time.DateOnly, files[0][len(name)+1:]); err == nil {
					root.Remove(files[0])
				}
				files = files[1:]
			}
		}
	}
	return root.OpenFile(name, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
}

func run(o options, l layout, launch launcher) error {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = ensureDir(root, "debug"); err != nil {
		return err
	}
	if err = ensureDir(root, "update"); err != nil {
		return err
	}
	f, err := openLog(root)
	if err != nil {
		return err
	}
	defer f.Close()
	// GUI launches may have no console. Always write the persistent log first.
	logger := log.New(io.MultiWriter(f, os.Stdout), "", log.LstdFlags)
	logger.Printf("发行根 %s，原入口 %s", l.dir, l.entry)
	report := func(e error) error {
		logger.Print(e)
		return errors.Join(e, writeJSON(root, "update/update_error.json", map[string]any{"error": e.Error(), "timestamp": time.Now().Unix()}))
	}
	lock, err := waitForExit(o, filepath.Join(l.dir, l.entry))
	if err != nil {
		return report(err)
	}
	next, err := update(root, l.entry, o.recovering, logger)
	if closeErr := lock.Close(); closeErr != nil {
		return report(errors.Join(err, closeErr))
	}
	if err != nil {
		err = report(err)
		if errors.Is(err, recoveryRequired) {
			return err
		}
	}
	if !regular(root, next) || checkParents(root, next) != nil {
		return report(errors.Join(err, fmt.Errorf("无法启动 %s", next)))
	}
	logger.Printf("重启 %s", path.Join(filepath.ToSlash(l.dir), next))
	if startErr := launch(l.dir, next, o.direct); startErr != nil {
		return report(errors.Join(err, fmt.Errorf("重启失败: %w", startErr)))
	}
	return err
}
