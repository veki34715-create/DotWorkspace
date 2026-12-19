package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func editPayload(name, before, after string) string {
	raw, _ := json.Marshal(map[string]any{"files": []map[string]string{{"path": name, "before": before, "after": after}}})
	return string(raw)
}
func writeFixture(t *testing.T, root, name, data string) string {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.WriteFile(p, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func contents(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReviewAndApplyRoundTrip(t *testing.T) {
	r := t.TempDir()
	before := "hello\r\nworld\n"
	after := "hello there\r\nworld\n"
	p := writeFixture(t, r, "main.go", before)
	plan, err := PrepareChanges(r, editPayload("main.go", before, after))
	if err != nil {
		t.Fatal(err)
	}
	if got := contents(t, p); got != before {
		t.Fatal("review modified file")
	}
	if !strings.Contains(plan.Preview, "hello there") || !strings.Contains(plan.Preview, `\r\n`) || !strings.Contains(plan.Preview, "BEFORE") || !strings.Contains(plan.Preview, "AFTER") {
		t.Fatalf("incomplete preview: %q", plan.Preview)
	}
	if len(plan.Paths()) != 1 || plan.Paths()[0] != "main.go" {
		t.Fatal("missing reviewed path")
	}
	if err = ApplyChanges(plan); err != nil {
		t.Fatal(err)
	}
	if got := contents(t, p); got != after {
		t.Fatal("replacement altered exact content")
	}
	if err = ApplyChanges(plan); err == nil {
		t.Fatal("stale plan applied twice")
	}
	entries, _ := os.ReadDir(r)
	if len(entries) != 1 {
		t.Fatal("temporary files left behind")
	}
}
func TestRejectMalformedAndStaleChanges(t *testing.T) {
	r := t.TempDir()
	p := writeFixture(t, r, "main.go", "previous")
	for _, s := range []string{
		editPayload("../main.go", "previous", "new"), editPayload("CON.go", "previous", "new"),
		editPayload("/outside/main.go", "previous", "new"), editPayload("C:\\main.go", "previous", "new"),
		editPayload("main.go", "different", "new"), editPayload("not-here.go", "", "new"),
		editPayload("main.go", "previous", "bidi\u202e"), editPayload("main.go", "previous", strings.Repeat("x", maxEditText+1)),
		`{"files":[{"path":"main.go","before":"previous","after":"new","run":"something"}]}`,
		`{"files":[{"Path":"main.go","before":"previous","after":"new"}]}`,
		`{"files":[{"path":"main.go","path":"main.go","before":"previous","after":"new"}]}`,
		`{"files":[],"files":[]}`, `{"files":[]}`, `null`,
		`{"files":[{"path":"main.go","after":"new"}]}`,
		`{"files":[{"path":"main.go","before":"previous","after":"new"},{"path":"MAIN.go","before":"previous","after":"new"}]}`,
		editPayload("main.go", "previous", "new") + " trailing",
	} {
		if _, err := PrepareChanges(r, s); err == nil {
			t.Fatalf("unexpectedly accepted %.90s", s)
		}
	}
	if got := contents(t, p); got != "previous" {
		t.Fatal("validation modified project")
	}
}
func TestAllTargetsPreflightBeforeApply(t *testing.T) {
	r := t.TempDir()
	a := writeFixture(t, r, "a.ts", "one")
	b := writeFixture(t, r, "b.ts", "two")
	plan, err := PrepareChanges(r, `{"files":[{"path":"a.ts","before":"one","after":"1"},{"path":"b.ts","before":"two","after":"2"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, r, "b.ts", "changed by editor")
	if err := ApplyChanges(plan); err == nil {
		t.Fatal("stale plan applied")
	}
	if contents(t, a) != "one" || contents(t, b) != "changed by editor" {
		t.Fatal("preflight failed to preserve existing files")
	}
}
func TestRefuseLinkAndSensitivePaths(t *testing.T) {
	r := t.TempDir()
	writeFixture(t, r, ".env", "secret")
	other := writeFixture(t, t.TempDir(), "main.go", "outside")
	if _, err := PrepareChanges(r, editPayload(".env", "secret", "new")); err == nil {
		t.Fatal("sensitive path accepted")
	}
	alias := filepath.Join(r, "link.go")
	if err := os.Symlink(other, alias); err != nil {
		t.Skip("symlink not available")
	}
	if _, err := PrepareChanges(r, editPayload("link.go", "outside", "new")); err == nil {
		t.Fatal("symlink accepted")
	}
	if contents(t, other) != "outside" {
		t.Fatal("outside file changed")
	}
}

func TestOnlySelectedFilesCanBeReviewed(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "main.go", "old")
	s := editPayload("main.go", "old", "new")
	if _, err := PrepareSelectedChanges(root, s, []string{"other.go"}); err == nil {
		t.Fatal("unselected file allowed")
	}
	if _, err := PrepareSelectedChanges(root, s, nil); err == nil {
		t.Fatal("empty selection allowed")
	}
	if _, err := PrepareSelectedChanges(root, s, []string{"main.go"}); err != nil {
		t.Fatal(err)
	}
}
