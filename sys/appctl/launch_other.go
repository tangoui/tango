//go:build !darwin || ios

package appctl

import (
	"os"
	"runtime"
)

func mainBundlePath() (string, error) {
	return "", ErrUnsupported
}

func helperBundlePath(string) (string, error) {
	return "", ErrUnsupported
}

func launchHelper(_ string, args []string) error {
	return launchMain(args)
}

func launchMain(args []string) error {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		return ErrUnsupported
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return launchExecutable(exe, args)
}
