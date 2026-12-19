package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxEditPayload = 2 << 20
	maxEditFiles   = 16
	maxEditText    = maxFileBytes
)

type change struct {
	name, before, after string
	identity            os.FileInfo
}

// ChangeSet is bound to the workspace and exact files that were previewed.
// An empty or reconstructed ChangeSet cannot be applied.
type ChangeSet struct {
	Preview string
	root    string
	changes []change
}

func (p ChangeSet) Paths() []string {
	out := make([]string, len(p.changes))
	for i, c := range p.changes {
		out[i] = c.name
	}
	return out
}

// object reads only the keys the caller explicitly recognizes. Unlike direct
// struct unmarshalling, keys are case-sensitive and duplicate keys are errors.
func editObject(d *json.Decoder, field func(string) error) error {
	v, err := d.Token()
	if err != nil || v != json.Delim('{') {
		return errors.New("expected a JSON object")
	}
	seen := map[string]bool{}
	for d.More() {
		v, err := d.Token()
		if err != nil {
			return err
		}
		k, ok := v.(string)
		if !ok || seen[k] {
			return errors.New("invalid or duplicate JSON key")
		}
		seen[k] = true
		if err := field(k); err != nil {
			return err
		}
	}
	v, err = d.Token()
	if err != nil || v != json.Delim('}') {
		return errors.New("incomplete JSON object")
	}
	return nil
}

func editTextOK(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, c := range s {
		if (unicode.IsControl(c) && c != '\t' && c != '\n' && c != '\r') || c == '\u061c' || c == '\u200e' || c == '\u200f' || (c >= '\u202a' && c <= '\u202e') || (c >= '\u2066' && c <= '\u2069') {
			return false
		}
	}
	return true
}
func editNameOK(name string) bool {
	if name == "" || len(name) > 1024 || !editTextOK(name) || strings.ContainsAny(name, "\\:\x00\t\n\r<>\x22|?*") || filepath.IsAbs(name) {
		return false
	}
	for _, p := range strings.Split(name, "/") {
		if p == "" || p == "." || p == ".." || strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") {
			return false
		}
		base := strings.ToUpper(strings.SplitN(p, ".", 2)[0])
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CLOCK$", "CONIN$", "CONOUT$":
			return false
		}
		if len(base) >= 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && strings.Contains("123456789¹²³", base[3:]) {
			return false
		}
	}
	return true
}

func readEdit(d *json.Decoder) (change, error) {
	fields := map[string]string{}
	err := editObject(d, func(k string) error {
		switch k {
		case "path", "before", "after":
		default:
			return errors.New("unknown file-change field")
		}
		v, err := d.Token()
		if err != nil {
			return err
		}
		s, ok := v.(string)
		if !ok {
			return errors.New("path, before, and after must all be strings")
		}
		fields[k] = s
		return nil
	})
	if err != nil {
		return change{}, err
	}
	if len(fields) != 3 {
		return change{}, errors.New("each edit needs path, before, and after")
	}
	c := change{name: fields["path"], before: fields["before"], after: fields["after"]}
	if !editNameOK(c.name) {
		return change{}, errors.New("use a workspace-relative file path, with forward slashes")
	}
	if len(c.before) > maxEditText || len(c.after) > maxEditText || !editTextOK(c.before) || !editTextOK(c.after) {
		return change{}, fmt.Errorf("%s: text is too large or contains unsupported control characters", c.name)
	}
	if c.before == c.after {
		return change{}, fmt.Errorf("%s: proposed content is unchanged", c.name)
	}
	return c, nil
}

// Show invisible whitespace and line endings without allowing source content
// to draw application separators or impersonate a second file in the review.
func reviewText(b *strings.Builder, prefix, s string) {
	if s == "" {
		fmt.Fprintf(b, "%s (empty)\n", prefix)
		return
	}
	for len(s) > 0 {
		j := strings.IndexByte(s, '\n')
		n := len(s)
		if j >= 0 {
			n = j + 1
		}
		line := s[:n]
		s = s[n:]
		fmt.Fprintf(b, "%s %s\n", prefix, strconv.Quote(line))
	}
}
func verifyEdit(root string, c change) (string, os.FileInfo, error) {
	path, err := safePath(root, filepath.FromSlash(c.name))
	if err != nil {
		return "", nil, err
	}
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() {
		return "", nil, fmt.Errorf("%s is not an existing regular file", c.name)
	}
	if fi.Mode().Perm()&0222 == 0 {
		return "", nil, fmt.Errorf("%s is read-only", c.name)
	}
	if c.identity != nil && !os.SameFile(c.identity, fi) {
		return "", nil, fmt.Errorf("%s was replaced since review", c.name)
	}
	s, err := readText(path)
	if err != nil {
		return "", nil, err
	}
	if s != c.before {
		return "", nil, fmt.Errorf("%s has different content; refresh the bundle and request new changes", c.name)
	}
	return path, fi, nil
}

func PrepareChanges(root, payload string) (ChangeSet, error) {
	return prepareChanges(root, payload, nil)
}

// PrepareSelectedChanges binds an incoming plan to the last prepared bundle
// before reading any referenced workspace file. Use the exact returned names.
func PrepareSelectedChanges(root, payload string, names []string) (ChangeSet, error) {
	allowed := make(map[string]bool, len(names))
	for _, name := range names {
		allowed[name] = true
	}
	return prepareChanges(root, payload, allowed)
}

func prepareChanges(root, payload string, allowed map[string]bool) (ChangeSet, error) {
	if len(payload) > maxEditPayload || !utf8.ValidString(payload) {
		return ChangeSet{}, errors.New("changes must be UTF-8 JSON no larger than 2 MiB")
	}
	if strings.TrimSpace(root) == "" {
		return ChangeSet{}, errors.New("choose a workspace first")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return ChangeSet{}, err
	}
	d := json.NewDecoder(strings.NewReader(payload))
	p := ChangeSet{root: root}
	names := map[string]bool{}
	err = editObject(d, func(k string) error {
		if k != "files" {
			return errors.New("expected only the files field")
		}
		v, err := d.Token()
		if err != nil || v != json.Delim('[') {
			return errors.New("files must be a JSON array")
		}
		for d.More() {
			if len(p.changes) >= maxEditFiles {
				return errors.New("too many changes (maximum 16)")
			}
			c, err := readEdit(d)
			if err != nil {
				return err
			}
			if allowed != nil && !allowed[c.name] {
				return fmt.Errorf("%s was not included in the prepared task", c.name)
			}
			key := strings.ToLower(c.name)
			if names[key] {
				return errors.New("duplicate file path")
			}
			names[key] = true
			_, fi, err := verifyEdit(root, c)
			if err != nil {
				return err
			}
			c.identity = fi
			for _, old := range p.changes {
				if os.SameFile(old.identity, fi) {
					return errors.New("same file targeted more than once")
				}
			}
			p.changes = append(p.changes, c)
		}
		v, err = d.Token()
		if err != nil || v != json.Delim(']') {
			return errors.New("incomplete files array")
		}
		return nil
	})
	if err != nil {
		return ChangeSet{}, err
	}
	if _, err := d.Token(); err != io.EOF {
		return ChangeSet{}, errors.New("unrecognized text after JSON; paste only one JSON object")
	}
	if len(p.changes) == 0 {
		return ChangeSet{}, errors.New("no files to edit")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Review all %d file replacement(s). No commands will run. Quoted lines show whitespace and exact line endings.\n\n", len(p.changes))
	for _, c := range p.changes {
		fmt.Fprintf(&b, "FILE: %s\nBEFORE (%d bytes)\n", c.name, len(c.before))
		reviewText(&b, "-", c.before)
		fmt.Fprintf(&b, "AFTER (%d bytes)\n", len(c.after))
		reviewText(&b, "+", c.after)
		b.WriteByte('\n')
	}
	p.Preview = b.String()
	return p, nil
}

func ApplyChanges(p ChangeSet) error {
	if p.root == "" || len(p.changes) == 0 || len(p.changes) > maxEditFiles {
		return errors.New("no reviewed changes to apply")
	}
	// Preflight every target before the first write. Each replacement is also
	// checked immediately before rename. This is not a multi-file transaction.
	for _, c := range p.changes {
		if _, _, err := verifyEdit(p.root, c); err != nil {
			return err
		}
	}
	var done []string
	for _, c := range p.changes {
		err := replaceReviewed(p.root, c)
		if err != nil {
			if len(done) > 0 {
				return fmt.Errorf("already applied: %s. Stopped at %s: %w", strings.Join(done, ", "), c.name, err)
			}
			return err
		}
		done = append(done, c.name)
	}
	return nil
}
func replaceReviewed(root string, c change) error {
	target, fi, err := verifyEdit(root, c)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".dot-workspace-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = f.Close(); _ = os.Remove(tmp) }()
	if _, err = f.WriteString(c.after); err != nil {
		return err
	}
	if err = f.Chmod(fi.Mode().Perm()); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	now, _, err := verifyEdit(root, c)
	if err != nil {
		return err
	}
	if now != target {
		return fmt.Errorf("%s changed location", c.name)
	}
	return os.Rename(tmp, target)
}
