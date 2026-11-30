package golden

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// inFolder makes tmp/pkg, the folder a test runs in, and runs the rest of the test there; the shots
// folder beside it is tmp/shots, as a README's docs/images sits beside a package.
func inFolder(t *testing.T) (tmp string) {
	t.Helper()
	tmp = t.TempDir()
	pkg := filepath.Join(tmp, "pkg")
	if err := os.Mkdir(pkg, 0o750); err != nil {
		t.Fatal(err)
	}
	t.Chdir(pkg)
	return tmp
}

// FileIn writes dir/file under -update, even where dir leaves the test's folder and is missing, and
// without -update holds the bytes exactly: a changed byte fails naming dir/file and the first line that
// differs.
//
// What it costs when this fails: a README's pictures, a folder outside any testdata, cannot be kept
// fresh by a test, and a stale one passes.
func TestAGoldenFileInIsTheBytesInAnotherFolder(t *testing.T) { //nolint:paralleltest // t.Chdir and the -update flag are the process's
	tmp := inFolder(t)
	*update = true
	r := &recorder{}
	FileIn(r, "../shots", "a.svg", []byte("one\ntwo\n"))
	*update = false
	if r.msg != "" {
		t.Fatalf("-update: %s", r.msg)
	}
	if b, err := os.ReadFile(filepath.Join(tmp, "shots", "a.svg")); err != nil || string(b) != "one\ntwo\n" {
		t.Fatalf("-update wrote %q, %v beside the test's folder, want the bytes", b, err)
	}
	r = &recorder{}
	FileIn(r, "../shots", "a.svg", []byte("one\ntwo\n"))
	if r.msg != "" {
		t.Errorf("the golden's own bytes failed: %s", r.msg)
	}
	r = &recorder{}
	FileIn(r, "../shots", "a.svg", []byte("one\nTWO\n"))
	for _, want := range []string{"../shots/a.svg", "line 2", `got  "TWO"`, `want "two"`} {
		if !strings.Contains(r.msg, want) {
			t.Errorf("a changed byte: the message %q does not say %q", r.msg, want)
		}
	}
	r = &recorder{}
	FileIn(r, "../nothing", "a.svg", []byte("x"))
	if !r.fatal || !strings.Contains(r.msg, "../nothing") {
		t.Errorf("a missing folder: fatal %v, message %q, want it fatal and naming ../nothing", r.fatal, r.msg)
	}
}

// FileIn refuses a file that leaves dir, in its name or through a link inside dir, and writes nothing.
//
// What it costs when this fails: a golden name from a table writes outside the folder the test named.
func TestAGoldenFileInRefusesAFileThatLeavesItsFolder(t *testing.T) { //nolint:paralleltest // t.Chdir and the -update flag are the process's
	tmp := inFolder(t)
	if err := os.Mkdir(filepath.Join(tmp, "shots"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(tmp, "outside"), 0o750); err != nil {
		t.Fatal(err)
	}
	*update = true
	defer func() { *update = false }()
	r := &recorder{}
	FileIn(r, "../shots", "../x.svg", []byte("x"))
	if !r.fatal {
		t.Errorf("../x.svg was not refused: %q", r.msg)
	}
	if _, err := os.Stat(filepath.Join(tmp, "x.svg")); err == nil {
		t.Error("../x.svg was written")
	}
	if err := os.Symlink(filepath.Join(tmp, "outside"), filepath.Join(tmp, "shots", "link")); err != nil {
		t.Logf("no link to try (a Windows runner may lack the privilege): %v", err)
		return // the name above is the row there
	}
	r = &recorder{}
	FileIn(r, "../shots", "link/y.svg", []byte("y"))
	if !r.fatal {
		t.Errorf("a file through a link out of dir was not refused: %q", r.msg)
	}
	if _, err := os.Stat(filepath.Join(tmp, "outside", "y.svg")); err == nil {
		t.Error("the file through the link was written")
	}
}
