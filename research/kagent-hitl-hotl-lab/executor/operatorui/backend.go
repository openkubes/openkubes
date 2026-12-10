package operatorui

import (
	"fmt"
	"os"
)

func regularDir(p string) error {
	v, e := os.Lstat(p)
	if e != nil || !v.IsDir() || v.Mode().Perm()&0077 != 0 {
		return fmt.Errorf("private directory unavailable")
	}
	return nil
}
