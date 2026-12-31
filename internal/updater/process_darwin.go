package updater

import "golang.org/x/sys/unix"

func parentAlive(pid int, created float64) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.pid", pid)
	if err == unix.ESRCH || err == unix.ENOENT {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(processes) == 0 {
		return false, nil
	}
	p := processes[0]
	start := p.Proc.P_starttime
	return p.Proc.P_pid == int32(pid) && p.Proc.P_stat != 5 && sameProcess(created, float64(start.Sec)+float64(start.Usec)/1e6), nil
}
