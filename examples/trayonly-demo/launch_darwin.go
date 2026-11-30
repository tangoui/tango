//go:build darwin && !ios

package main

import (
	"os"
	"os/exec"
)

func launchRole(args []string) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	flags, err := macLaunchArguments(executable, args, os.Getenv("TANGO_LAUNCH_BACKGROUND") == "1")
	if err != nil {
		return err
	}
	cmd := exec.Command("/usr/bin/open", flags...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
