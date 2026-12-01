// Package appinstall decides what an install request means for a target and
// turns it into a path a driver can install: it validates the package kind
// against the target (an .ipa cannot run on a simulator, an .apk not on iOS,
// ...) and unpacks .zip archives that wrap an .apk, .ipa or .app.
package appinstall

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"howett.net/plist"
)

// Target is the kind of device an app is installed on.
type Target int

const (
	Android      Target = iota // real device or emulator (adb)
	IOSDevice                  // real iPhone / iPad
	IOSSimulator               // iOS Simulator
)

func (t Target) String() string {
	switch t {
	case Android:
		return "Android"
	case IOSDevice:
		return "iOS device"
	case IOSSimulator:
		return "iOS simulator"
	}
	return "unknown"
}

// Prepared is an installable path. Call Cleanup when the install is done.
type Prepared struct {
	Path    string // .apk or .ipa file, or .app directory
	Cleanup func()
}

// Extensions the HTTP upload and the UI accept (an .app is a directory and
// cannot be uploaded; zip it).
var UploadExts = []string{".apk", ".ipa", ".zip"}

// Prepare validates path for target and returns the path to install.
func Prepare(path string, t Target) (Prepared, error) {
	noop := func() {}
	st, err := os.Stat(path)
	if err != nil {
		return Prepared{}, fmt.Errorf("appinstall: package not found: %w", err)
	}
	lower := strings.ToLower(strings.TrimRight(path, "/"))
	switch {
	case st.IsDir():
		if !strings.HasSuffix(lower, ".app") {
			return Prepared{}, errors.New("appinstall: a directory must be an .app bundle (zip it to upload)")
		}
		if err := checkApp(path, t); err != nil {
			return Prepared{}, err
		}
		return Prepared{Path: path, Cleanup: noop}, nil
	case strings.HasSuffix(lower, ".apk"):
		if t != Android {
			return Prepared{}, fmt.Errorf("appinstall: an .apk installs on Android only, not on an %s", t)
		}
		return Prepared{Path: path, Cleanup: noop}, nil
	case strings.HasSuffix(lower, ".ipa"):
		if err := checkIPA(t); err != nil {
			return Prepared{}, err
		}
		return Prepared{Path: path, Cleanup: noop}, nil
	case strings.HasSuffix(lower, ".zip"):
		return prepareZip(path, t)
	case strings.HasSuffix(lower, ".aab"), strings.HasSuffix(lower, ".apks"), strings.HasSuffix(lower, ".xapk"):
		return Prepared{}, errors.New("appinstall: Android app bundles (.aab/.apks/.xapk) are not supported; install a universal .apk or a .zip containing one")
	}
	return Prepared{}, fmt.Errorf("appinstall: unsupported package %q (use .apk, .ipa, .app or .zip)", filepath.Base(path))
}

func checkIPA(t Target) error {
	switch t {
	case IOSDevice:
		return nil
	case IOSSimulator:
		return errors.New("appinstall: an .ipa is a device build and cannot run on the iOS Simulator; build the app for the simulator and install the .app (or a .zip of it)")
	}
	return fmt.Errorf("appinstall: an .ipa installs on iOS devices only, not on %s", t)
}

// checkApp validates an .app directory against the target.
func checkApp(dir string, t Target) error {
	if t == Android {
		return errors.New("appinstall: an .app bundle installs on iOS only, not on Android")
	}
	plats, err := supportedPlatforms(dir)
	if err != nil || len(plats) == 0 {
		return nil // no readable platform info: let the installer decide
	}
	hasSim, hasDev := false, false
	for _, p := range plats {
		switch strings.ToLower(p) {
		case "iphonesimulator":
			hasSim = true
		case "iphoneos":
			hasDev = true
		}
	}
	if t == IOSSimulator && !hasSim {
		return errors.New("appinstall: this .app is not built for the iOS Simulator (built for a device); build it for the iphonesimulator SDK")
	}
	if t == IOSDevice && hasSim && !hasDev {
		return errors.New("appinstall: this .app is a simulator build and cannot be installed on a real device")
	}
	return nil
}

func supportedPlatforms(dir string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, "Info.plist"))
	if err != nil {
		return nil, err
	}
	var info struct {
		Platforms []string `plist:"CFBundleSupportedPlatforms"`
	}
	if _, err := plist.Unmarshal(b, &info); err != nil {
		return nil, err
	}
	return info.Platforms, nil
}

func prepareZip(zipPath string, t Target) (Prepared, error) {
	dir, err := os.MkdirTemp("", "pocketlab-unzip-")
	if err != nil {
		return Prepared{}, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := extractZip(zipPath, dir); err != nil {
		cleanup()
		return Prepared{}, err
	}
	path, err := pick(dir, t)
	if err != nil {
		cleanup()
		return Prepared{}, err
	}
	return Prepared{Path: path, Cleanup: cleanup}, nil
}

// pick finds the single installable inside an extracted archive.
func pick(root string, t Target) (string, error) {
	var apks, ipas, apps []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		depth := strings.Count(rel, string(filepath.Separator))
		lower := strings.ToLower(d.Name())
		switch {
		case d.IsDir() && strings.HasSuffix(lower, ".app"):
			apps = append(apps, p)
			return filepath.SkipDir // never look inside a bundle
		case d.IsDir() && depth >= 3:
			return filepath.SkipDir
		case !d.IsDir() && strings.HasSuffix(lower, ".apk"):
			apks = append(apks, p)
		case !d.IsDir() && strings.HasSuffix(lower, ".ipa"):
			ipas = append(ipas, p)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(apks)
	sort.Strings(ipas)
	sort.Strings(apps)
	switch t {
	case Android:
		return only(apks, ".apk", root, "Android needs an .apk inside the zip")
	case IOSDevice:
		if len(ipas) > 0 {
			return only(ipas, ".ipa", root, "")
		}
		p, err := only(apps, ".app", root, "iOS device needs an .ipa or .app inside the zip")
		if err != nil {
			return "", err
		}
		return p, checkApp(p, t)
	default: // IOSSimulator
		if len(apps) == 0 && len(ipas) > 0 {
			return "", checkIPA(t)
		}
		p, err := only(apps, ".app", root, "the iOS Simulator needs a simulator .app inside the zip")
		if err != nil {
			return "", err
		}
		return p, checkApp(p, t)
	}
}

func only(found []string, kind, root, none string) (string, error) {
	switch len(found) {
	case 0:
		return "", fmt.Errorf("appinstall: %s", none)
	case 1:
		return found[0], nil
	}
	names := make([]string, len(found))
	for i, f := range found {
		names[i], _ = filepath.Rel(root, f)
	}
	return "", fmt.Errorf("appinstall: zip contains %d %s packages (%s); keep exactly one", len(found), kind, strings.Join(names, ", "))
}
