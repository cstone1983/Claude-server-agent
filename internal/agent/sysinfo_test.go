package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlyUnusedKernels(t *testing.T) {
	dir := t.TempDir()
	write := func(name, s string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(s), 0o644)
		return p
	}
	pin := write("pin", "6.8.12-43-pve\n")
	run := write("osrelease", "6.8.12-43-pve\n")
	other := write("osrelease2", "7.0.14-30-pve\n")
	kern := write("pkgs1", "proxmox-kernel-7.0.14-32-pve-signed\n")
	mixed := write("pkgs2", "proxmox-kernel-7.0.14-32-pve-signed\nlibc6\n")
	empty := write("pkgs3", "")
	missing := filepath.Join(dir, "nope")

	cases := []struct {
		name           string
		pin, run, pkgs string
		want           bool
	}{
		{"pinned, only newer kernel", pin, run, kern, true},
		{"pinned, other package too", pin, run, mixed, false},
		{"running another kernel than the pin", pin, other, kern, false},
		{"no pin", missing, run, kern, false},
		{"no package list", pin, run, missing, false},
		{"empty package list", pin, run, empty, false},
	}
	for _, c := range cases {
		if got := onlyUnusedKernels(c.pin, c.run, c.pkgs); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
