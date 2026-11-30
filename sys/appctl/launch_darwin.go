//go:build darwin && !ios

package appctl

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func mainBundlePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return mainBundleFromExecutable(exe)
}

func mainBundleFromExecutable(exe string) (string, error) {
	macOS := filepath.Dir(exe)
	contents := filepath.Dir(macOS)
	bundle := filepath.Dir(contents)
	if filepath.Base(macOS) != "MacOS" || filepath.Base(contents) != "Contents" || !isAppBundlePath(bundle) {
		return "", fmt.Errorf("appctl: executable %q is outside a macOS app bundle", exe)
	}
	helpers := filepath.Dir(bundle)
	outerContents := filepath.Dir(helpers)
	main := filepath.Dir(outerContents)
	if filepath.Base(helpers) == "Helpers" && filepath.Base(outerContents) == "Contents" && isAppBundlePath(main) {
		return main, nil
	}
	return bundle, nil
}

func isAppBundlePath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".app")
}

func helperBundlePath(name string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return helperBundleFromExecutable(exe, name)
}

func helperBundleFromExecutable(exe, name string) (string, error) {
	if !helperName.MatchString(name) {
		return "", fmt.Errorf("appctl: invalid helper app name %q", name)
	}
	main, err := mainBundleFromExecutable(exe)
	if err != nil {
		return "", err
	}
	bundle := filepath.Join(main, "Contents", "Helpers", name+".app")
	info, err := os.Stat(bundle)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", &fs.PathError{Op: "locate helper app", Path: bundle, Err: fs.ErrInvalid}
	}
	return bundle, nil
}

func launchHelper(name string, args []string) error {
	bundle, err := HelperBundlePath(name)
	if err != nil {
		return err
	}
	return openBundle(bundle, true, args)
}

func launchMain(args []string) error {
	bundle, err := MainBundlePath()
	if err != nil {
		return err
	}
	return openBundle(bundle, false, args)
}

func openBundle(bundle string, helper bool, args []string) error {
	flags := openBundleArguments(bundle, helper, os.Getenv("TANGO_LAUNCH_BACKGROUND") == "1", args)
	if out, err := exec.Command("/usr/bin/open", flags...).CombinedOutput(); err != nil {
		return fmt.Errorf("appctl: open %q: %w: %s", bundle, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func openBundleArguments(bundle string, helper, background bool, args []string) []string {
	flags := []string{"-n"}
	if helper || background {
		flags = append(flags, "-g")
	}
	if background {
		flags = append(flags, "--env", "TANGO_LAUNCH_BACKGROUND=1")
	}
	flags = append(flags, bundle)
	if len(args) != 0 {
		flags = append(flags, "--args")
		flags = append(flags, args...)
	}
	return flags
}
