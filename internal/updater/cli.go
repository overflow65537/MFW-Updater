package updater

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type options struct {
	pid                int
	created            float64
	exe, startup       string
	timeout, poll      time.Duration
	direct, recovering bool
}

func parse(args []string) (options, error) {
	var o options
	set := flag.NewFlagSet("MFWUpdater -update", flag.ContinueOnError)
	set.IntVar(&o.pid, "parent-pid", 0, "CFA PID")
	set.Float64Var(&o.created, "parent-create-time", 0, "Unix seconds")
	set.StringVar(&o.exe, "mfw-exe-path", "", "CFA executable")
	set.StringVar(&o.startup, "startup-executable-name", "", "original executable name")
	set.BoolVar(&o.direct, "direct-run", false, "forward --direct-run")
	timeout := set.Float64("shutdown-timeout", 180, "seconds")
	poll := set.Float64("wait-poll", 0.25, "seconds")
	if err := set.Parse(args); err != nil {
		return o, err
	}
	o.timeout = time.Duration(*timeout * float64(time.Second))
	o.poll = time.Duration(*poll * float64(time.Second))
	if o.pid < 0 || o.pid > math.MaxInt32 || o.timeout <= 0 || o.poll <= 0 || o.created < 0 ||
		math.IsNaN(o.created) || math.IsInf(o.created, 0) || set.NArg() > 0 {
		return o, errors.New("无效进程或等待参数")
	}
	return o, nil
}

func generate(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, source := range []string{"github", "mirror"} {
		for _, mode := range []string{"full", "hotfix"} {
			prefix := fmt.Sprintf("%s_%s_%d", source, mode, time.Now().UnixNano())
			m := metadata{Source: source, Mode: mode, Name: prefix + ".zip", DownloadTime: time.Now().UTC().Format(time.RFC3339), Version: "v1.2.3"}
			if err := writeJSON(root, "metadata_"+prefix+".json", m); err != nil {
				return err
			}
		}
	}
	return nil
}

func Run(args []string, version string) error {
	if len(args) > 0 && args[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if len(args) > 0 && args[0] == "-generate-metadata" {
		if len(args) > 1 {
			return generate(args[1])
		}
		dir := filepath.Dir(self)
		if base := filepath.Base(dir); base == "MFWUpdater" || base == "MFWUpdater1" {
			dir = filepath.Dir(dir)
		}
		return generate(filepath.Join(dir, incoming))
	}
	auto := len(args) > 0
	if auto {
		if args[0] != "-update" {
			return errors.New("用法: MFWUpdater [-update | -generate-metadata [目录] | --version]")
		}
		args = args[1:]
	}
	o, err := parse(args)
	if err != nil {
		return err
	}
	if !auto {
		in := bufio.NewScanner(os.Stdin)
		fmt.Println("1. 标准更新 / Standard update\n2. 恢复更新 / Recovery update")
		if !in.Scan() {
			return errors.New("未选择更新模式")
		}
		switch strings.TrimSpace(in.Text()) {
		case "1":
		case "2":
			fmt.Println("按回车键重放最近备份的更新包 / Press Enter to restore")
			if !in.Scan() {
				return errors.New("已取消恢复")
			}
			o.recovering = true
		default:
			return errors.New("无效选择")
		}
	}
	l, err := locate(o, self)
	if err != nil {
		return err
	}
	return run(o, l, restart)
}
