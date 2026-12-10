package cli

import (
	"runtime"
	"strings"
	"testing"

	"github.com/lminii/envs/internal/link"
)

// assertNoControl fails when text holds ESC or a C1 control character.
func assertNoControl(t *testing.T, where, text string) {
	t.Helper()
	if strings.ContainsAny(text, "\x1b\u009b") {
		t.Errorf("%s holds a control character: %q", where, text)
	}
}

func TestPrintableIgnoreRule(t *testing.T) {
	for _, tc := range []struct {
		name, content, want string
	}{
		{"ESC", ".env[s\x1b]*\n", ".gitignore:1:.env[s?]*"},
		{"C1 CSI", ".env[s\u009b]*\n", ".gitignore:1:.env[s?]*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			b := newDevice(t)
			b.login(w.remote, false)

			r := b.fails(gitProject(t, tc.content), "", tc.want, "list")
			assertNoControl(t, "list stderr", r.stderr)

			statusLine := "Link file  ignored by git (" + tc.want + ")"
			r = b.pipe(gitProject(t, tc.content), "", "status")
			if !strings.Contains(r.stdout, statusLine) {
				t.Errorf("status stdout = %q, want it to contain %q", r.stdout, statusLine)
			}
			assertNoControl(t, "status stdout", r.stdout)

			dir := gitProject(t, tc.content)
			r = w.a.ok(dir, "", "init", "other")
			if !strings.Contains(r.stderr, tc.want) {
				t.Errorf("init stderr = %q, want it to contain %q", r.stderr, tc.want)
			}
			assertNoControl(t, "init stderr", r.stderr)

			r = w.a.pipe(dir, "", "status")
			if !strings.Contains(r.stdout, statusLine) {
				t.Errorf("linked status stdout = %q, want it to contain %q", r.stdout, statusLine)
			}
			assertNoControl(t, "linked status stdout", r.stdout)
		})
	}
}

func TestPrintableFolder(t *testing.T) {
	for _, tc := range []struct {
		name, folder, want string
	}{
		{"ESC", "app\x1b[2K", "app?[2K"},
		{"C1 CSI", "app\u009b2K", "app?2K"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "ESC" && runtime.GOOS == "windows" {
				t.Skip("Windows folder names cannot hold ESC")
			}
			w := newWorld(t)
			dir := projectDir(t, tc.folder)
			if err := link.Write(dir, "myapp"); err != nil {
				t.Fatal(err)
			}

			w.a.prompts = nil
			w.a.lines = []string{"no"}
			w.a.fails(dir, "", "the answer was not \"yes\"", "list")
			if len(w.a.prompts) != 1 {
				t.Fatalf("prompts = %q, want exactly one", w.a.prompts)
			}
			if !strings.Contains(w.a.prompts[0], tc.want) {
				t.Errorf("prompt = %q, want it to contain %q", w.a.prompts[0], tc.want)
			}
			assertNoControl(t, "prompt", w.a.prompts[0])

			r := w.a.pipeFails(dir, "", "is not a trusted folder", "list")
			if !strings.Contains(r.stderr, tc.want) {
				t.Errorf("list stderr = %q, want it to contain %q", r.stderr, tc.want)
			}
			assertNoControl(t, "list stderr", r.stderr)

			r = w.a.pipe(dir, "", "status")
			if !strings.Contains(r.stdout, tc.want) {
				t.Errorf("status stdout = %q, want it to contain %q", r.stdout, tc.want)
			}
			assertNoControl(t, "status stdout", r.stdout)

			r = w.a.ok(dir, "", "init", "other")
			for _, want := range []string{"Linked ", tc.want} {
				if !strings.Contains(r.stdout, want) {
					t.Errorf("init stdout = %q, want it to contain %q", r.stdout, want)
				}
			}
			assertNoControl(t, "init stdout", r.stdout)

			w.a.pipeFails(dir, "", "the store has no values for other/dev", "list")
		})
	}
}
