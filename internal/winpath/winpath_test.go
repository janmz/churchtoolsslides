package winpath

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeviceAndHost(t *testing.T) {
	for _, tt := range []struct {
		path   string
		device bool
		host   string
	}{
		{`C:\Vorlagen\a.potx`, false, ""},
		{`a.potx`, false, ""},
		{`\\NAS\Folien\a.potx`, false, "nas"},
		{`//nas/Folien/a.potx`, false, "nas"},
		{`\/nas\Folien`, false, "nas"},
		{`\\nas@SSL\Folien`, false, "nas@ssl"},
		{`\\.\pipe\x`, true, ""},
		{`//./C:/x`, true, ""},
		{`\\?\UNC\nas\x`, true, ""},
		{`\??\C:\x`, true, ""},
		{`\\nas\PIPE\x`, true, ""},
		{`\\\nas\x`, true, ""},
	} {
		if d, h := IsDevice(tt.path), Host(tt.path); d != tt.device || h != tt.host {
			t.Errorf("%s: %v, %q", tt.path, d, h)
		}
	}
}

func TestInUserProfile(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if !InUserProfile(filepath.Join(home, "Desktop", "a.potx")) || InUserProfile(filepath.Join(filepath.Dir(home), "andere", "a.potx")) {
		t.Error("profile not recognised")
	}
}
