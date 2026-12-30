package vfs

import "os"

// MakePrivate leaves a file to its owner: mode 0600, a directory 0700.
func (Disk) MakePrivate(p string) error {
	i, err := os.Stat(p)
	if err != nil {
		return err
	}
	if i.IsDir() {
		return os.Chmod(p, 0o700)
	}
	return os.Chmod(p, 0o600)
}
