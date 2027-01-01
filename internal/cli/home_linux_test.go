package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPrepareHomeScript(t *testing.T) {
	t.Parallel()
	if os.Geteuid() != 0 {
		t.Skip("changing directory ownership requires root")
	}
	home := t.TempDir()
	config := filepath.Join(home, ".config")
	cargo := filepath.Join(home, ".cargo")
	docker := filepath.Join(home, ".docker")
	for _, dir := range []string{config, docker} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chown(docker, 2000, 2001); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(config, "keep")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-ec", prepareHomeScript, "dx-home", "1000:1001", home, cargo, config, docker)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prepare home: %v: %s", err, out)
	}
	for _, tt := range []struct {
		path     string
		uid, gid uint32
	}{
		{home, 1000, 1001}, {config, 1000, 1001}, {cargo, 1000, 1001},
		{docker, 2000, 2001}, {file, 0, 0},
	} {
		info, err := os.Stat(tt.path)
		if err != nil {
			t.Fatal(err)
		}
		stat := info.Sys().(*syscall.Stat_t)
		if stat.Uid != tt.uid || stat.Gid != tt.gid {
			t.Errorf("%s owner = %d:%d, want %d:%d", tt.path, stat.Uid, stat.Gid, tt.uid, tt.gid)
		}
	}
}
