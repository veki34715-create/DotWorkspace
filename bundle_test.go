package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, root, name, content string) string {
	t.Helper()
	full := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return full
}
func TestBundleExactAndRelative(t *testing.T) {
	root := t.TempDir()
	p := put(t, root, "src/main.ts", "const a = 1;\r\n")
	b, err := BuildBundle(root, "Change a to 2", []string{p, p})
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Names) != 1 || b.Names[0] != "src/main.ts" || !strings.Contains(b.Text, `const a = 1;\r\n`) || strings.Contains(b.Text, root) {
		t.Fatalf("bad bundle: %+v", b)
	}
	if _, err := BuildBundle("", "Task only", nil); err != nil {
		t.Fatal(err)
	}
}
func TestBundleRejectsUnsafeInput(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	vals := []string{put(t, other, "outside.go", "text"), put(t, root, ".env", "SECRET=foo"), put(t, root, ".git/config.json", "{}"), put(t, root, "node_modules/x.js", "text"), put(t, root, "credentials.json", "{}"), put(t, root, "binary.ts", "a\x00b"), put(t, root, "big.ts", strings.Repeat("x", maxFileBytes+1)), put(t, root, "looks-ok.ts", "sk-proj-"+strings.Repeat("A", 32))}
	for _, val := range vals {
		if _, err := BuildBundle(root, "Review", []string{val}); err == nil {
			t.Errorf("accepted %s", val)
		}
	}
	p := filepath.Join(root, "symlink.ts")
	if os.Symlink(vals[0], p) == nil {
		if _, err := BuildBundle(root, "Review", []string{p}); err == nil {
			t.Error("accepted a symlink")
		}
	}
	a := put(t, root, "a.ts", strings.Repeat("x", maxFileBytes/2+1))
	b := put(t, root, "b.ts", strings.Repeat("y", maxFileBytes/2+1))
	if _, err := BuildBundle(root, "review", []string{a, b}); err == nil {
		t.Error("accepted total over budget")
	}
}
func TestValidateDotURL(t *testing.T) {
	for in, want := range map[string]string{"": DefaultDotURL, " https://chatgpt.com/dots ": DefaultDotURL, "https://chatgpt.com/dots?id=my_test-1~test": "https://chatgpt.com/dots?id=my_test-1~test"} {
		got, err := ValidateDotURL(in)
		if err != nil || got != want {
			t.Errorf("%q => %q (%v)", in, got, err)
		}
	}
	for _, v := range []string{"http://chatgpt.com/dots", "https://chatgpt.com.evil.example/dots", "https://username@chatgpt.com/dots", "https://chatgpt.com:443/dots", "https://chatgpt.com/dots?q=task", "https://chatgpt.com/dots?id=one&id=two", "https://chatgpt.com/dots#x", "https://chatgpt.com/dots?id=foo%0Abar", "https://chatgpt.com/%64ots"} {
		if _, err := ValidateDotURL(v); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
}

func TestCodingRoundtrip(t *testing.T) {
	root := t.TempDir()
	original := "console.log(\"hello\");\n"
	updated := "console.log(\"Bok\");\n"
	path := put(t, root, "src/hello.js", original)
	b, err := BuildBundle(root, "Change the greeting to Bok", []string{path})
	if err != nil {
		t.Fatal(err)
	}
	payload := `{"files":[{"path":"src/hello.js","before":"console.log(\"hello\");\n","after":"console.log(\"Bok\");\n"}]}`
	plan, err := PrepareSelectedChanges(root, payload, b.Names)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan.Preview, "Bok") {
		t.Fatal("preview has no edit")
	}
	before, err := os.ReadFile(path)
	if err != nil || string(before) != original {
		t.Fatal("review changed original")
	}
	if err := ApplyChanges(plan); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != updated {
		t.Fatal("did not apply the reviewed edit")
	}
}
