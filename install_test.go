package dx_test

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const curlStub = `#!/bin/bash
set -euo pipefail
dest=""
url=""
while [ "$#" -gt 0 ]; do
    case "$1" in
        -o) dest="$2"; shift 2 ;;
        -*) shift ;;
        *) url="$1"; shift ;;
    esac
done
[ -n "$dest" ] || exit 90
case "$url" in
    */get-docker.sh) cp "$DOCKER_INSTALL_FIXTURE" "$dest" ;;
    *) cp "$RELEASE_FIXTURES/${url##*/}" "$dest" ;;
esac
`

type installFixture struct {
	root       string
	binDir     string
	homeDir    string
	installDir string
	releases   string
}

func newInstallFixture(t *testing.T) installFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("installer tests require a Unix shell")
	}
	root := t.TempDir()
	fixture := installFixture{
		root:       root,
		binDir:     filepath.Join(root, "bin"),
		homeDir:    filepath.Join(root, "home"),
		installDir: filepath.Join(root, "install"),
		releases:   filepath.Join(root, "releases"),
	}
	for _, dir := range []string{fixture.binDir, fixture.homeDir, fixture.installDir, fixture.releases} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}
	fixture.linkTools(t)
	fixture.writeStub(t, "uname", "#!/bin/bash\nif [ \"${1:-}\" = -m ]; then echo x86_64; else printf '%s\\n' \"${FAKE_UNAME:-Linux}\"; fi\n")
	fixture.writeStub(t, "id", "#!/bin/bash\n[ \"${1:-}\" = -u ] && { echo 0; exit 0; }\nexit 0\n")
	fixture.writeStub(t, "sleep", "#!/bin/bash\nexit 0\n")
	fixture.writeStub(t, "systemctl", "#!/bin/bash\nexit 0\n")
	fixture.writeStub(t, "curl", curlStub)
	fixture.writeRelease(t)
	fixture.writeDockerInstaller(t)
	return fixture
}

func (f installFixture) linkTools(t *testing.T) {
	t.Helper()
	for _, name := range []string{"awk", "bash", "cat", "chmod", "cp", "grep", "gzip", "mkdir", "mktemp", "mv", "rm", "sha256sum", "sh", "tar", "touch"} {
		target, err := exec.LookPath(name)
		if err != nil {
			t.Fatalf("required test tool %s: %v", name, err)
		}
		if err := os.Symlink(target, filepath.Join(f.binDir, name)); err != nil {
			t.Fatalf("link %s: %v", name, err)
		}
	}
}

func (f installFixture) writeStub(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.binDir, name), []byte(content), 0o700); err != nil {
		t.Fatalf("write %s stub: %v", name, err)
	}
}

func (f installFixture) writeRelease(t *testing.T) {
	t.Helper()
	archivePath := filepath.Join(f.releases, "dx_0.2.0_linux_amd64.tar.gz")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	binary := []byte("#!/bin/sh\necho dx fixture\n")
	if err := tw.WriteHeader(&tar.Header{Name: "dx", Mode: 0o755, Size: int64(len(binary))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(contents)
	line := fmt.Sprintf("%x  %s\n", sum, filepath.Base(archivePath))
	if err := os.WriteFile(filepath.Join(f.releases, "checksums.txt"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f installFixture) writeDockerInstaller(t *testing.T) {
	t.Helper()
	content := fmt.Sprintf(`#!/bin/sh
cat > '%s' <<'DOCKER'
#!/bin/bash
[ "${1:-}" = info ] && exit 0
exit 0
DOCKER
chmod +x '%s'
touch '%s'
`, filepath.Join(f.binDir, "docker"), filepath.Join(f.binDir, "docker"), filepath.Join(f.root, "docker-installed"))
	if err := os.WriteFile(filepath.Join(f.root, "docker-installer"), []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
}

func (f installFixture) writeDocker(t *testing.T, infoStatus int) {
	t.Helper()
	content := fmt.Sprintf("#!/bin/bash\n[ \"${1:-}\" = info ] && exit %d\nexit 0\n", infoStatus)
	f.writeStub(t, "docker", content)
}

func (f installFixture) run(t *testing.T, policy string) (string, int) {
	t.Helper()
	script, err := filepath.Abs("install.sh")
	if err != nil {
		t.Fatal(err)
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is unavailable")
	}
	cmd := exec.Command(bash, script)
	cmd.Dir = f.root
	cmd.Env = []string{
		"PATH=" + f.binDir,
		"HOME=" + f.homeDir,
		"DX_INSTALL_DIR=" + f.installDir,
		"DX_INSTALL_DOCKER=" + policy,
		"DX_VERSION=v0.2.0",
		"DX_RELEASE_BASE=https://fixture.invalid/releases/v0.2.0",
		"DX_DOCKER_INSTALL_URL=https://fixture.invalid/get-docker.sh",
		"RELEASE_FIXTURES=" + f.releases,
		"DOCKER_INSTALL_FIXTURE=" + filepath.Join(f.root, "docker-installer"),
	}
	output, runErr := cmd.CombinedOutput()
	if runErr == nil {
		return string(output), 0
	}
	var exitErr *exec.ExitError
	if !errors.As(runErr, &exitErr) {
		t.Fatalf("run installer: %v\n%s", runErr, output)
	}
	return string(output), exitErr.ExitCode()
}

func TestInstallerDockerDependencyFlows(t *testing.T) {
	tests := []struct {
		name          string
		policy        string
		dockerStatus  *int
		wantCode      int
		wantOutput    string
		wantInstalled bool
		wantDocker    bool
	}{
		{name: "docker ready", policy: "no", dockerStatus: intPointer(0), wantInstalled: true},
		{name: "install accepted", policy: "yes", wantInstalled: true, wantDocker: true},
		{name: "install declined", policy: "no", wantCode: 1, wantOutput: "Docker was not installed"},
		{name: "non-interactive prompt", policy: "ask", wantCode: 1, wantOutput: "no interactive terminal is available"},
		{name: "daemon stopped", policy: "no", dockerStatus: intPointer(1), wantCode: 1, wantOutput: "unavailable to the current user"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := newInstallFixture(t)
			if tt.dockerStatus != nil {
				fixture.writeDocker(t, *tt.dockerStatus)
			}
			output, code := fixture.run(t, tt.policy)
			if code != tt.wantCode {
				t.Fatalf("exit code = %d, want %d\n%s", code, tt.wantCode, output)
			}
			if tt.wantOutput != "" && !strings.Contains(output, tt.wantOutput) {
				t.Fatalf("output missing %q:\n%s", tt.wantOutput, output)
			}
			_, installErr := os.Stat(filepath.Join(fixture.installDir, "dx"))
			if (installErr == nil) != tt.wantInstalled {
				t.Fatalf("installed = %v, want %v: %v\n%s", installErr == nil, tt.wantInstalled, installErr, output)
			}
			_, dockerErr := os.Stat(filepath.Join(fixture.root, "docker-installed"))
			if (dockerErr == nil) != tt.wantDocker {
				t.Fatalf("Docker installed = %v, want %v: %v", dockerErr == nil, tt.wantDocker, dockerErr)
			}
		})
	}
}

func TestInstallerRejectsBadChecksum(t *testing.T) {
	fixture := newInstallFixture(t)
	fixture.writeDocker(t, 0)
	checksumPath := filepath.Join(fixture.releases, "checksums.txt")
	if err := os.WriteFile(checksumPath, []byte(strings.Repeat("0", 64)+"  dx_0.2.0_linux_amd64.tar.gz\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, code := fixture.run(t, "no")
	if code != 1 || !strings.Contains(output, "checksum verification failed") {
		t.Fatalf("bad checksum result: code=%d output=%s", code, output)
	}
	if _, err := os.Stat(filepath.Join(fixture.installDir, "dx")); !os.IsNotExist(err) {
		t.Fatalf("dx installed after checksum failure: %v", err)
	}
}

func intPointer(value int) *int {
	return &value
}
