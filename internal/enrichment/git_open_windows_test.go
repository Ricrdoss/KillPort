package enrichment

import (
	"testing"
)

func TestWindowsVolumeValidation(t *testing.T) {
	for _, path := range []string{`\\host\share\HEAD`, `\\?\C:\HEAD`, `\\.\PhysicalDrive0`, `\??\C:\HEAD`, `C:HEAD`, `C:\work\file:stream\HEAD`, `C:\con\HEAD`} {
		if _, err := diskPath(path); err == nil {
			t.Errorf("accepted non-disk path %q", path)
		}
	}
	for _, device := range []string{`\Device\Mup\share`, `\Device\LanmanRedirector\share`, `\??\D:\substituted`, `\Device\HarddiskVolume`, `\Device\HarddiskVolume1\other`} {
		if localDevice(device) {
			t.Errorf("accepted non-volume device %q", device)
		}
	}
	if !localDevice(`\Device\HarddiskVolume12`) {
		t.Fatal("rejected local volume")
	}
}
