package ledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/locusipse/planar/internal/store"
)

// A second clone is not taken for a repository on a volume that is not
// mounted; one that is removed from a disk that is there is.
func TestAVolumeThatIsNotMountedHasNotMoved(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Test", "-c", "user.email=test@example.invalid",
			"-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	git("init", "--quiet")
	git("remote", "add", "origin", "https://example.invalid/app")
	git("commit", "--quiet", "--allow-empty", "-m", "first")
	e := &Env{Cwd: dir}
	now, err := e.repository("app", dir)
	if err != nil {
		t.Fatal(err)
	}
	for path, moved := range map[string]bool{
		"/Volumes/planar-test-no-such-volume/app": false,
		filepath.Join(dir, "removed"):             true,
	} {
		old := store.Repository{Name: "app", Path: path, Clone: path + "/.git", Origin: now.Origin, Head: now.Head}
		reg := &registry{Projects: []entry{{ID: "p", Repositories: []store.Repository{old}}}}
		found, _, _, err := e.moved(reg, e.checkoutOf(dir))
		if err != nil || (found != nil) != moved {
			t.Errorf("%s: moved %v, %v", path, found != nil, err)
		}
	}
}
