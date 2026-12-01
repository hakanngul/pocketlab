package appinstall

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mkZip(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pkg.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return p
}

func plistFor(platform string) string {
	return `<?xml version="1.0" encoding="UTF-8"?><plist version="1.0"><dict><key>CFBundleSupportedPlatforms</key><array><string>` +
		platform + `</string></array></dict></plist>`
}

func file(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func appDir(t *testing.T, platform string) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), "My.app")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if platform != "" {
		if err := os.WriteFile(filepath.Join(d, "Info.plist"), []byte(plistFor(platform)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func TestPlainPackages(t *testing.T) {
	apk, ipa := file(t, "a.apk", "x"), file(t, "a.IPA", "x")
	cases := []struct {
		name string
		path string
		t    Target
		want string // "" = ok, else error substring
	}{
		{"apk android", apk, Android, ""},
		{"apk ios device", apk, IOSDevice, "Android only"},
		{"apk simulator", apk, IOSSimulator, "Android only"},
		{"ipa device", ipa, IOSDevice, ""},
		{"ipa simulator", ipa, IOSSimulator, "cannot run on the iOS Simulator"},
		{"ipa android", ipa, Android, "iOS devices only"},
		{"app sim ok", appDir(t, "iPhoneSimulator"), IOSSimulator, ""},
		{"app device build on sim", appDir(t, "iPhoneOS"), IOSSimulator, "not built for the iOS Simulator"},
		{"sim app on device", appDir(t, "iPhoneSimulator"), IOSDevice, "simulator build"},
		{"app device ok", appDir(t, "iPhoneOS"), IOSDevice, ""},
		{"app no plist", appDir(t, ""), IOSSimulator, ""},
		{"app android", appDir(t, "iPhoneOS"), Android, "iOS only"},
		{"aab", file(t, "a.aab", "x"), Android, "not supported"},
		{"unknown", file(t, "a.txt", "x"), Android, "unsupported package"},
		{"missing", filepath.Join(t.TempDir(), "nope.apk"), Android, "not found"},
	}
	for _, c := range cases {
		p, err := Prepare(c.path, c.t)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			} else {
				p.Cleanup()
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want substring %q", c.name, err, c.want)
		}
	}
}

func TestZip(t *testing.T) {
	info := func(p string) string { return plistFor(p) }
	cases := []struct {
		name  string
		files map[string]string
		t     Target
		want  string // suffix of the picked path, or "!substring" for an error
	}{
		{"android apk", map[string]string{"build/app.apk": "x", "__MACOSX/._app.apk": "x"}, Android, "app.apk"},
		{"android none", map[string]string{"readme.txt": "x"}, Android, "!needs an .apk"},
		{"android two", map[string]string{"a.apk": "x", "b.apk": "x"}, Android, "!keep exactly one"},
		{"android ipa only", map[string]string{"a.ipa": "x"}, Android, "!needs an .apk"},
		{"device ipa", map[string]string{"a.ipa": "x"}, IOSDevice, "a.ipa"},
		{"device payload app", map[string]string{"Payload/My.app/Info.plist": info("iPhoneOS")}, IOSDevice, "My.app"},
		{"device sim app refused", map[string]string{"My.app/Info.plist": info("iPhoneSimulator")}, IOSDevice, "!simulator build"},
		{"sim app", map[string]string{"My.app/Info.plist": info("iPhoneSimulator"), "My.app/bin": "x"}, IOSSimulator, "My.app"},
		{"sim ipa only", map[string]string{"a.ipa": "x"}, IOSSimulator, "!cannot run on the iOS Simulator"},
		{"sim device app", map[string]string{"My.app/Info.plist": info("iPhoneOS")}, IOSSimulator, "!not built for the iOS Simulator"},
		{"sim two apps", map[string]string{"A.app/Info.plist": info("iPhoneSimulator"), "B.app/Info.plist": info("iPhoneSimulator")}, IOSSimulator, "!keep exactly one"},
	}
	for _, c := range cases {
		p, err := Prepare(mkZip(t, c.files), c.t)
		if strings.HasPrefix(c.want, "!") {
			if err == nil || !strings.Contains(err.Error(), c.want[1:]) {
				t.Errorf("%s: err %v, want substring %q", c.name, err, c.want[1:])
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !strings.HasSuffix(p.Path, c.want) {
			t.Errorf("%s: path %q, want suffix %q", c.name, p.Path, c.want)
		}
		if _, err := os.Stat(p.Path); err != nil {
			t.Errorf("%s: picked path missing: %v", c.name, err)
		}
		p.Cleanup()
		if _, err := os.Stat(p.Path); err == nil {
			t.Errorf("%s: cleanup did not remove extraction", c.name)
		}
	}
}

func TestZipRejectsTraversal(t *testing.T) {
	_, err := Prepare(mkZip(t, map[string]string{"../evil.apk": "x"}), Android)
	if err == nil || !strings.Contains(err.Error(), "unsafe path") {
		t.Fatalf("want unsafe path error, got %v", err)
	}
}

func TestZipSizeLimit(t *testing.T) {
	old := maxExtracted
	maxExtracted = 10
	defer func() { maxExtracted = old }()
	_, err := Prepare(mkZip(t, map[string]string{"a.apk": strings.Repeat("x", 100)}), Android)
	if err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("want size limit error, got %v", err)
	}
}

func TestNotAZip(t *testing.T) {
	if _, err := Prepare(file(t, "x.zip", "not a zip"), Android); err == nil || !strings.Contains(err.Error(), "not a valid zip") {
		t.Fatalf("got %v", err)
	}
}

func TestInspectMatchesPrepare(t *testing.T) {
	info := plistFor
	cases := map[string]map[string]string{
		"apk":        {"a.apk": "x"},
		"ipa":        {"a.ipa": "x"},
		"simapp":     {"My.app/Info.plist": info("iPhoneSimulator"), "My.app/bin": "x"},
		"devapp":     {"Payload/My.app/Info.plist": info("iPhoneOS")},
		"noplist":    {"My.app/bin": "x"},
		"two apks":   {"a.apk": "x", "b.apk": "x"},
		"nothing":    {"r.txt": "x"},
		"app + ipa":  {"My.app/Info.plist": info("iPhoneSimulator"), "a.ipa": "x"},
		"apk + app":  {"a.apk": "x", "My.app/Info.plist": info("iPhoneSimulator")},
		"macos junk": {"__MACOSX/._a.apk": "x", "a.apk": "x"},
	}
	for name, files := range cases {
		z := mkZip(t, files)
		got, err := Inspect(z)
		can := map[Target]bool{}
		if err == nil {
			for _, tg := range got.Targets {
				can[tg] = true
			}
		}
		for _, tg := range []Target{Android, IOSDevice, IOSSimulator} {
			p, perr := Prepare(z, tg)
			if perr == nil {
				p.Cleanup()
			}
			if (perr == nil) != can[tg] {
				t.Errorf("%s/%s: Prepare ok=%v but Inspect says %v (%v)", name, tg, perr == nil, can[tg], err)
			}
		}
	}
	if i, err := Inspect("x.apk"); err != nil || i.Kind != "apk" {
		t.Errorf("apk: %v %v", i, err)
	}
	if _, err := Inspect("x.txt"); err == nil {
		t.Error("txt must fail")
	}
}
