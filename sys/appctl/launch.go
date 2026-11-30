package appctl

import (
	"fmt"
	"os/exec"
	"regexp"
)

var helperName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// MainBundlePath returns the absolute path to the containing main macOS
// app bundle. From a tan helper app it returns the outer bundle. Other
// platforms return ErrUnsupported.
func MainBundlePath() (string, error) {
	return mainBundlePath()
}

// HelperBundlePath returns the absolute path to a helper declared in
// macos.helperApps in tan.json. It works from either the main macOS app
// or one of its helpers. Other platforms return ErrUnsupported.
func HelperBundlePath(name string) (string, error) {
	return helperBundlePath(name)
}

// LaunchHelper starts the named macOS helper app in the background with
// args. On Windows and Linux it starts the current executable with args.
// Other platforms return ErrUnsupported. Use sys/single to route repeated
// launches to an existing instance.
func LaunchHelper(name string, args ...string) error {
	if !helperName.MatchString(name) {
		return fmt.Errorf("appctl: invalid helper app name %q", name)
	}
	return launchHelper(name, args)
}

// LaunchMain starts the containing main macOS app with args. On Windows
// and Linux it starts the current executable with args. Other platforms
// return ErrUnsupported.
func LaunchMain(args ...string) error {
	return launchMain(args)
}

func launchExecutable(exe string, args []string) error {
	cmd := exec.Command(exe, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
