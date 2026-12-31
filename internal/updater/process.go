package updater

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

func lockPath(anchor string) string {
	// Match tempfile.gettempdir() in CFA, including Windows' TEMP/TMP order.
	dir := os.TempDir()
	for _, k := range []string{"TMPDIR", "TEMP", "TMP"} {
		if v := os.Getenv(k); v != "" {
			if info, err := os.Stat(v); err == nil && info.IsDir() {
				dir = v
				break
			}
		}
	}
	hash := sha256.Sum256([]byte(anchor))
	return filepath.Join(dir, fmt.Sprintf("mfw_single_instance_%x.lock", hash[:8]))
}

func sameProcess(expected, actual float64) bool {
	return expected == 0 || math.Abs(expected-actual) < 0.01
}

func waitForExit(o options, anchor string) (*os.File, error) {
	end := time.Now().Add(o.timeout)
	for {
		running, err := parentAlive(o.pid, o.created)
		if err != nil {
			return nil, fmt.Errorf("检查父进程: %w", err)
		}
		if !running {
			f, err := os.OpenFile(lockPath(anchor), os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				return nil, err
			}
			ok, err := tryLock(f)
			if ok {
				return f, nil
			}
			f.Close()
			if err != nil {
				return nil, err
			}
		}
		if time.Until(end) <= 0 {
			return nil, errors.New("等待 CFA 退出或释放单实例锁超时")
		}
		time.Sleep(min(o.poll, time.Until(end)))
	}
}
