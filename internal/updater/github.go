package updater

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/tidwall/jsonc"
)

// Current CFA applies project hotfixes itself. Older versions hand off a
// repository archive whose interface identifies the subtree to install.
func readInterface(root *os.Root, dir string) (string, map[string]any, error) {
	for _, file := range []string{"interface.jsonc", "interface.json"} {
		name := path.Join(dir, file)
		if info, err := root.Lstat(name); err == nil && !info.Mode().IsRegular() {
			return "", nil, fmt.Errorf("无效的 interface 文件 %s", name)
		}
		data, err := root.ReadFile(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", nil, err
		}
		var doc map[string]any
		if err = json.Unmarshal(jsonc.ToJSON(data), &doc); err != nil || doc == nil {
			return "", nil, fmt.Errorf("无法读取 %s", name)
		}
		return name, doc, nil
	}
	return "", nil, fmt.Errorf("未找到 %s 的 interface 配置", dir)
}

func (p *plan) github(root *os.Root, version string) (*plan, error) {
	_, current, err := readInterface(root, ".")
	if err != nil {
		return nil, err
	}
	name, _ := current["name"].(string)
	if !singleName(name) || protected(name) {
		return nil, errors.New("无法确认资源名称")
	}
	dst := path.Join("bundle", name)
	if _, err = root.Lstat(dst); errors.Is(err, fs.ErrNotExist) {
		dst = name
	}
	if err = checkParents(root, dst+"/interface.json"); err != nil {
		return nil, err
	}
	oldFile, oldDoc, err := readInterface(root, dst)
	if err != nil {
		return nil, err
	}

	var base string
	err = fs.WalkDir(root.FS(), ready, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == "interface.json" || d.Name() == "interface.jsonc" {
			if base != "" && base != path.Dir(file) {
				return errors.New("资源包内存在多个 interface 目录")
			}
			base = path.Dir(file)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if base == "" {
		return nil, errors.New("热更新包缺少 interface")
	}
	file, doc, err := readInterface(root, base)
	if err != nil {
		return nil, err
	}
	if doc["name"] != name || oldDoc["name"] != name {
		return nil, errors.New("热更新资源名称不匹配")
	}
	doc["version"] = version
	var setting struct {
		Embedded *bool `json:"embedded"`
	}
	for _, dir := range []string{base, dst} {
		data, err := root.ReadFile(path.Join(dir, "CFA_setting.json"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &setting); err != nil {
			return nil, err
		}
		break
	}
	if setting.Embedded != nil {
		agent, _ := doc["agent"].(map[string]any)
		if agent == nil {
			agent = map[string]any{}
			doc["agent"] = agent
		}
		agent["embedded"] = *setting.Embedded
	}
	data, err := json.MarshalIndent(doc, "", "    ")
	if err != nil {
		return nil, err
	}
	if err = root.WriteFile(file, data, 0600); err != nil {
		return nil, err
	}

	// Preserve the original interface filename, even across JSON/JSONC changes.
	p.replace(file, oldFile)
	trees := map[string]bool{}
	for key, field := range map[string]string{"resource": "path", "controller": "attach_resource_path"} {
		values, _ := oldDoc[key].([]any)
		for _, value := range values {
			config, _ := value.(map[string]any)
			paths, _ := config[field].([]any)
			for _, raw := range paths {
				s, ok := raw.(string)
				if !ok || s == "" {
					continue
				}
				if strings.HasPrefix(s, "{PROJECT_DIR}") {
					s = strings.TrimLeft(strings.TrimPrefix(s, "{PROJECT_DIR}"), "/\\")
				}
				if s == "." || s == "" {
					trees["pipeline"] = true
					continue
				}
				dir, err := relative(s)
				if err != nil {
					return nil, err
				}
				trees[path.Join(dir, "pipeline")] = true
			}
		}
	}
	for tree := range trees {
		src := path.Join(base, tree)
		if info, err := root.Lstat(src); errors.Is(err, fs.ErrNotExist) {
			src = ""
		} else if err != nil {
			return nil, err
		} else if !info.IsDir() {
			return nil, fmt.Errorf("无效 pipeline 目录 %s", src)
		}
		p.replaceTree(src, path.Join(dst, tree))
	}
	for _, dir := range []string{path.Dir(base), base} {
		if dir == work {
			continue
		}
		src := path.Join(dir, "agent")
		if info, err := root.Lstat(src); err == nil && info.IsDir() {
			p.replaceTree(src, path.Join(dst, "agent"))
			trees["agent"] = true
			break
		}
	}
	err = p.addFiles(root, base, func(rel string, d fs.DirEntry) (string, bool, error) {
		skip := trees[rel] || rel == "interface.json" || rel == "interface.jsonc"
		return path.Join(dst, rel), skip, nil
	})
	return p, err
}
