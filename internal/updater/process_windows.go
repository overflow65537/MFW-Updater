package updater

import (
	"os"

	"golang.org/x/sys/windows"
)

func tryLock(f *os.File) (bool, error) {
	// Match msvcrt.locking's first-byte convention when the updater creates the file.
	info, err := f.Stat()
	if err != nil {
		return false, err
	}
	if info.Size() == 0 {
		if _, err := f.WriteAt([]byte{'0'}, 0); err != nil && err != windows.ERROR_LOCK_VIOLATION {
			return false, err
		}
	}
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{})
	if err == windows.ERROR_LOCK_VIOLATION {
		return false, nil
	}
	return err == nil, err
}

func parentAlive(pid int, created float64) (bool, error) {
	if pid <= 0 {
		return false, nil
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err == windows.ERROR_INVALID_PARAMETER {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h)
	if created != 0 {
		var start, exit, kernel, user windows.Filetime
		if err = windows.GetProcessTimes(h, &start, &exit, &kernel, &user); err != nil {
			return false, err
		}
		if !sameProcess(created, float64(start.Nanoseconds())/1e9) {
			return false, nil
		}
	}
	state, err := windows.WaitForSingleObject(h, 0)
	return state == uint32(windows.WAIT_TIMEOUT), err
}
