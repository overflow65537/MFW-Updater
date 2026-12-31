package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/bodgit/sevenzip"
)

// All package paths use slash separators, including manifests generated on Windows.
func relative(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if !utf8.ValidString(name) || strings.ContainsAny(name, ":\x00") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("非法路径 %q", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || (part != "." && strings.TrimRight(part, " .") != part) {
			return "", fmt.Errorf("非法路径 %q", name)
		}
	}
	name = path.Clean(name)
	if name == "." || !filepath.IsLocal(name) {
		return "", fmt.Errorf("非法路径 %q", name)
	}
	return name, nil
}

func supported(name string) bool {
	name = strings.ToLower(name)
	return strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") ||
		strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".7z") || strings.HasSuffix(name, ".exe")
}

type unpacker struct {
	root  *os.Root
	links map[string]string
	count int
}

func unpack(file *os.File, dir *os.Root) error {
	u := &unpacker{root: dir, links: make(map[string]string)}
	name := strings.ToLower(file.Name())
	if strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") {
		if err := u.tarGz(file); err != nil {
			return err
		}
	} else {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if err = u.compressed(file, info.Size(), name); err != nil {
			return err
		}
	}
	if u.count == 0 {
		return errors.New("更新包为空")
	}
	// Publish links last. No archive file can be written through a symlink.
	for name, target := range u.links {
		if err := dir.Symlink(target, name); err != nil {
			return err
		}
	}
	return nil
}

func linkWithin(name, target string) bool {
	if target == "" || strings.ContainsAny(target, "\\:\x00") || path.IsAbs(target) {
		return false
	}
	return filepath.IsLocal(path.Join(path.Dir(name), target))
}

func (u *unpacker) put(raw string, mode fs.FileMode, size int64, data io.Reader) error {
	if mode.IsDir() && (raw == "." || raw == "./") {
		return nil
	}
	name, err := relative(raw)
	if err != nil {
		return err
	}
	if mode.IsDir() {
		return u.root.MkdirAll(name, 0755)
	}
	if err = u.root.MkdirAll(path.Dir(name), 0755); err != nil {
		return err
	}
	if mode&fs.ModeSymlink != 0 {
		target, err := io.ReadAll(io.LimitReader(data, 4097))
		if err != nil {
			return err
		}
		if len(target) > 4096 || !linkWithin(name, string(target)) || u.links[name] != "" {
			return fmt.Errorf("无效符号链接 %q", raw)
		}
		u.links[name] = string(target)
		return nil
	}
	if !mode.IsRegular() || size < 0 {
		return fmt.Errorf("不支持的文件类型 %q", raw)
	}
	out, err := u.root.OpenFile(name, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode.Perm()|0600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, data)
	if err = errors.Join(err, out.Close()); err != nil {
		return fmt.Errorf("解包 %s: %w", name, err)
	}
	if n != size {
		return fmt.Errorf("%s 长度不符，预期 %d，得到 %d", name, size, n)
	}
	u.count++
	return nil
}

func (u *unpacker) compressed(r io.ReaderAt, size int64, name string) error {
	if !strings.HasSuffix(name, ".7z") {
		z, err := zip.NewReader(r, size)
		if err == nil {
			for _, entry := range z.File {
				stream, err := entry.Open()
				if err != nil {
					return err
				}
				err = u.put(entry.Name, entry.Mode(), int64(entry.UncompressedSize64), stream)
				if err = errors.Join(err, stream.Close()); err != nil {
					return err
				}
			}
			return nil
		}
		if !strings.HasSuffix(name, ".exe") {
			return err
		}
	}
	z, err := sevenzip.NewReader(r, size)
	if err != nil {
		return err
	}
	for _, entry := range z.File {
		stream, err := entry.Open()
		if err != nil {
			return err
		}
		crc := crc32.NewIEEE()
		err = u.put(entry.Name, entry.Mode(), int64(entry.UncompressedSize), io.TeeReader(stream, crc))
		if err = errors.Join(err, stream.Close()); err != nil {
			return err
		}
		if entry.CRC32 != 0 && crc.Sum32() != entry.CRC32 {
			return fmt.Errorf("7z 成员校验失败 %s", entry.Name)
		}
	}
	return nil
}

func (u *unpacker) tarGz(r io.Reader) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		item, err := tr.Next()
		if err == io.EOF {
			// tar can finish before gzip verifies its trailer.
			_, err = io.Copy(io.Discard, gz)
			return err
		}
		if err != nil {
			return err
		}
		var reader io.Reader = tr
		switch item.Typeflag {
		case tar.TypeDir, tar.TypeReg:
		case tar.TypeSymlink:
			reader = strings.NewReader(item.Linkname)
		case tar.TypeLink:
			target, err := relative(item.Linkname)
			if err != nil {
				return err
			}
			f, err := u.root.Open(target)
			if err != nil {
				return err
			}
			info, err := f.Stat()
			if err == nil {
				err = u.put(item.Name, info.Mode(), info.Size(), f)
			}
			if err = errors.Join(err, f.Close()); err != nil {
				return err
			}
			continue
		default:
			return fmt.Errorf("不支持的 tar 条目 %s", item.Name)
		}
		if err = u.put(item.Name, item.FileInfo().Mode(), item.Size, reader); err != nil {
			return err
		}
	}
}
