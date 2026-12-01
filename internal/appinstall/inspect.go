package appinstall

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"howett.net/plist"

	"pocketlab/internal/device"
)

// TargetOf maps a device to its install target.
func TargetOf(info device.Info) Target {
	switch {
	case info.Platform == device.PlatformAndroid:
		return Android
	case info.Platform == device.PlatformSimulator || info.Simulator:
		return IOSSimulator
	}
	return IOSDevice
}

// Name is the stable API name of a target ("android", "ios-device", "ios-simulator").
func (t Target) Name() string {
	switch t {
	case Android:
		return "android"
	case IOSDevice:
		return "ios-device"
	case IOSSimulator:
		return "ios-simulator"
	}
	return ""
}

// Info says what a package file is and which targets it can be installed on.
type Info struct {
	Kind    string   // "apk", "ipa" or "zip"
	Targets []Target // never empty on success
}

// Inspect classifies a package file without extracting it. A zip is judged by
// its entry names and by the Info.plist of the .app inside, so it is cheap
// even for large archives. The result matches what Prepare accepts.
func Inspect(file string) (Info, error) {
	lower := strings.ToLower(file)
	switch {
	case strings.HasSuffix(lower, ".apk"):
		return Info{Kind: "apk", Targets: []Target{Android}}, nil
	case strings.HasSuffix(lower, ".ipa"):
		return Info{Kind: "ipa", Targets: []Target{IOSDevice}}, nil
	case strings.HasSuffix(lower, ".zip"):
		return inspectZip(file)
	}
	return Info{}, fmt.Errorf("appinstall: unsupported package %q (use .apk, .ipa or .zip)", path.Base(file))
}

func inspectZip(file string) (Info, error) {
	zr, err := zip.OpenReader(file)
	if err != nil {
		return Info{}, fmt.Errorf("appinstall: not a valid zip: %w", err)
	}
	defer zr.Close()
	var apks, ipas int
	apps := map[string]*zip.File{} // .app dir (zip path) -> its Info.plist entry, nil if none
	for _, f := range zr.File {
		n := f.Name
		if strings.HasPrefix(n, "__MACOSX/") || f.Mode()&0o170000 == 0o120000 {
			continue
		}
		low := strings.ToLower(n)
		if i := strings.Index(low, ".app/"); i >= 0 {
			root := n[:i+4]
			if _, ok := apps[root]; !ok {
				apps[root] = nil
			}
			if strings.ToLower(n) == strings.ToLower(root)+"/info.plist" {
				apps[root] = f
			}
			continue
		}
		switch {
		case strings.HasSuffix(low, ".apk") && !f.FileInfo().IsDir():
			apks++
		case strings.HasSuffix(low, ".ipa") && !f.FileInfo().IsDir():
			ipas++
		}
	}
	var t []Target
	if apks == 1 {
		t = append(t, Android)
	}
	// Device: an .ipa wins over an .app (as in Prepare). Simulator: only an .app counts.
	canDev, canSim := ipas == 1, false
	if len(apps) == 1 {
		for _, pf := range apps {
			plats := zipPlatforms(pf)
			hasSim, hasDev := false, false
			for _, p := range plats {
				switch strings.ToLower(p) {
				case "iphonesimulator":
					hasSim = true
				case "iphoneos":
					hasDev = true
				}
			}
			unknown := len(plats) == 0
			canSim = unknown || hasSim
			if ipas == 0 {
				canDev = unknown || hasDev || !hasSim
			}
		}
	}
	if canDev {
		t = append(t, IOSDevice)
	}
	if canSim {
		t = append(t, IOSSimulator)
	}
	if len(t) == 0 {
		return Info{}, errors.New("appinstall: the zip has no installable package (needs exactly one .apk, one .ipa, or one .app)")
	}
	return Info{Kind: "zip", Targets: t}, nil
}

func zipPlatforms(f *zip.File) []string {
	if f == nil || f.UncompressedSize64 > 4<<20 {
		return nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, 4<<20))
	if err != nil {
		return nil
	}
	var info struct {
		Platforms []string `plist:"CFBundleSupportedPlatforms"`
	}
	if _, err := plist.Unmarshal(b, &info); err != nil {
		return nil
	}
	return info.Platforms
}
