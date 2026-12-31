package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"time"
)

const (
	incoming = "update/new_version"
	archives = "update/update_back"
	metaFile = incoming + "/update_metadata.json"
)

type metadata struct {
	Source       string `json:"source"`
	Mode         string `json:"mode"`
	Version      string `json:"version"`
	Name         string `json:"package_name"`
	DownloadTime string `json:"download_time"`
	Attempts     int    `json:"attempts"`
}

type pending struct {
	metadata
	file, meta string
}

func writeJSON(root *os.Root, file string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	temp := fmt.Sprintf("%s.%d.tmp", file, time.Now().UnixNano())
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err == nil {
		err = root.Rename(temp, file)
	}
	if err != nil {
		root.Remove(temp)
	}
	return err
}

func latest(root *os.Root, dir string) (string, error) {
	items, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return "", err
	}
	var newest time.Time
	var name string
	for _, item := range items {
		if !supported(item.Name()) || !singleName(item.Name()) || !item.Type().IsRegular() {
			continue
		}
		info, err := item.Info()
		if err != nil {
			return "", err
		}
		if info.ModTime().After(newest) {
			newest = info.ModTime()
			name = item.Name()
		}
	}
	return name, nil
}

func selectPackage(root *os.Root, recovering bool) (pending, error) {
	var job pending
	dir, meta := incoming, metaFile
	if recovering {
		dir = archives
		name, err := latest(root, dir)
		if err != nil || name == "" {
			return job, err
		}
		job.Name = name
		meta = path.Join(dir, name+".metadata.json")
	}
	if info, err := root.Lstat(meta); err == nil {
		if !info.Mode().IsRegular() {
			return job, errors.New("元数据必须是普通文件")
		}
		data, err := root.ReadFile(meta)
		if err != nil {
			return job, err
		}
		var m metadata
		if err = json.Unmarshal(data, &m); err != nil {
			return job, fmt.Errorf("更新元数据无效: %w", err)
		}
		if m.Source != "github" && m.Source != "mirror" && m.Source != "local" ||
			m.Mode != "full" && m.Mode != "hotfix" || m.Source == "local" && m.Mode != "full" || m.Attempts < 0 {
			return job, errors.New("不支持的更新来源、模式或尝试次数")
		}
		if recovering {
			m.Name = job.Name
		}
		if m.Name == "" {
			m.Name = "update.zip"
		}
		job.metadata = m
		job.meta = meta
	} else if errors.Is(err, fs.ErrNotExist) {
		job.Source, job.Mode = "local", "full"
		if !recovering {
			job.Name, err = latest(root, dir)
			if err != nil {
				return job, err
			}
		}
	} else {
		return job, err
	}
	if job.Name == "" {
		return job, nil
	}
	if !singleName(job.Name) || !supported(job.Name) {
		return job, fmt.Errorf("无效包名 %q", job.Name)
	}
	file := path.Join(dir, job.Name)
	if !regular(root, file) {
		return job, fmt.Errorf("指定的包不存在或为空 %s", file)
	}
	job.file = file
	return job, nil
}

func (j pending) store(root *os.Root, success bool) error {
	dir := archives
	if !success {
		dir = "update/failed"
	}
	if err := ensureDir(root, dir); err != nil {
		return err
	}
	name := j.Name
	for i := 1; ; i++ {
		dst := path.Join(dir, name)
		_, err1 := root.Lstat(dst)
		_, err2 := root.Lstat(dst + ".metadata.json")
		if errors.Is(err1, fs.ErrNotExist) && errors.Is(err2, fs.ErrNotExist) {
			break
		}
		if err1 != nil && !errors.Is(err1, fs.ErrNotExist) {
			return err1
		}
		if err2 != nil && !errors.Is(err2, fs.ErrNotExist) {
			return err2
		}
		name = fmt.Sprintf("%d_%s", i, j.Name)
	}
	dst := path.Join(dir, name)
	if err := root.Rename(j.file, dst); err != nil {
		return err
	}
	now := time.Now()
	err := root.Chtimes(dst, now, now)
	if j.meta != "" {
		err = errors.Join(err, root.Rename(j.meta, dst+".metadata.json"))
	}
	return err
}
