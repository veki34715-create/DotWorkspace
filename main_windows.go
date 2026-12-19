//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

// Native desktop controls; no webview, injected events, or logged-in browser access.
// kernel32 is already loaded by the Go runtime. Resolve each other DLL to
// the operating system directory, never beside the project or executable.
var uiKernel = syscall.NewLazyDLL("kernel32.dll")

func uiSysDir() string {
	var b [32768]uint16
	n, _, _ := uiKernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	if n == 0 || n >= uintptr(len(b)) {
		panic("Windows system directory unavailable")
	}
	return syscall.UTF16ToString(b[:n])
}

var uiSystemDir = uiSysDir()

func uiDLL(name string) *syscall.LazyDLL { return syscall.NewLazyDLL(filepath.Join(uiSystemDir, name)) }

var uiUser = uiDLL("user32.dll")
var uiShell = uiDLL("shell32.dll")
var uiGDI = uiDLL("gdi32.dll")
var uiOLE = uiDLL("ole32.dll")
var uiDialog = uiDLL("comdlg32.dll")

func uiCall(d *syscall.LazyDLL, n string, args ...uintptr) uintptr {
	r, _, _ := d.NewProc(n).Call(args...)
	return r
}
func uiW(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

// Keep pointers passed through Win32 uintptr calls alive until the synchronous UI event completes.
var uiKeep []any

func uiStr(s string) uintptr    { return uiPtr(uiW(s)) }
func uiPtr[T any](p *T) uintptr { uiKeep = append(uiKeep, p); return uintptr(unsafe.Pointer(p)) }
func uiSigned(i int) uintptr    { return uintptr(int64(i)) }
func uiSend(h uintptr, m int, w, l uintptr) uintptr {
	return uiCall(uiUser, "SendMessageW", h, uintptr(m), w, l)
}
func uiSet(h uintptr, s string) { uiCall(uiUser, "SetWindowTextW", h, uiStr(s)) }
func uiText(h uintptr) string {
	n := int(uiCall(uiUser, "GetWindowTextLengthW", h))
	if n <= 0 {
		return ""
	}
	b := make([]uint16, n+1)
	uiCall(uiUser, "GetWindowTextW", h, uiPtr(&b[0]), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func uiLines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

var uiSmoke bool
var uiSmokeAnswer uintptr = 7

func uiMsg(h uintptr, s string, flags uintptr) uintptr {
	if uiSmoke {
		return uiSmokeAnswer
	}
	return uiCall(uiUser, "MessageBoxW", h, uiStr(s), uiStr("Dot Workspace"), flags)
}
func uiErr(h uintptr, err error) {
	if err != nil {
		uiMsg(h, err.Error(), 0x10)
	}
}
func uiEnable(h uintptr, b bool) {
	var x uintptr
	if b {
		x = 1
	}
	uiCall(uiUser, "EnableWindow", h, x)
}
func uiMove(h uintptr, x, y, w, k int) {
	if w < 1 {
		w = 1
	}
	if k < 1 {
		k = 1
	}
	uiCall(uiUser, "MoveWindow", h, uiSigned(uiS(x)), uiSigned(uiS(y)), uintptr(uiS(w)), uintptr(uiS(k)), 1)
}
func uiS(x int) int     { return (x*uiDPI + 48) / 96 }
func uiUnits(x int) int { return (x*96 + uiDPI/2) / uiDPI }
func uiFont(pt, weight int) uintptr {
	return uiCall(uiGDI, "CreateFontW", uiSigned(-(pt*uiDPI+36)/72), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uiStr("Segoe UI"))
}
func uiCtl(parent uintptr, cls, txt string, style, ex uintptr, id int) uintptr {
	h := uiCall(uiUser, "CreateWindowExW", ex, uiStr(cls), uiStr(txt), 0x50000000|style, 0, 0, 10, 10, parent, uintptr(id), uiInstance, 0)
	if h != 0 {
		uiSend(h, 0x30, uiRegular, 1)
	}
	return h
}
func uiNote(h uintptr, s string) { uiSet(h, s) }

type uiPoint struct{ X, Y int32 }
type uiRect struct{ L, T, R, B int32 }
type uiMinmax struct{ Reserved, MaxSize, MaxPos, MinTrack, MaxTrack uiPoint }
type uiWndClass struct {
	Style                         uint32
	WndProc                       uintptr
	CExtra, WExtra                int32
	Instance, Icon, Cursor, Brush uintptr
	MenuName, ClassName           *uint16
}
type uiEvent struct {
	HWnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          uiPoint
	Private        uint32
}
type uiBrowse struct {
	Owner, Root     uintptr
	Display, Title  *uint16
	Flags           uint32
	Callback, Param uintptr
	Image           int32
}
type uiOpenFile struct {
	Size                         uint32
	Owner, Instance              uintptr
	Filter, CustomFilter         *uint16
	MaxCustomFilter, FilterIndex uint32
	File                         *uint16
	MaxFile                      uint32
	FileTitle                    *uint16
	MaxFileTitle                 uint32
	InitialDir, Title            *uint16
	Flags                        uint32
	FileOffset, FileExtension    uint16
	DefExt                       *uint16
	CustData, Hook               uintptr
	Template                     *uint16
	ReservedP                    uintptr
	Reserved, FlagsEx            uint32
}

var uiInstance, uiMain, uiReview, uiRegular, uiTitle uintptr
var uiDPI = 96
var uiRootIndex int = -1
var uiPrefs Settings
var uiSelected []string
var uiBundle Bundle
var uiBuilt, uiReady bool
var uiChanges ChangeSet
var uiChangeReady bool
var uiMainClass = "DotWorkspaceNativeWindow1"
var uiReviewClass = "DotWorkspaceReviewWindow1"
var uiControls = map[int]uintptr{}
var uiReviewControls = map[int]uintptr{}

const (
	uHeading = 101 + iota
	uSubtitle
	uRootLabel
	uRoots
	uFolder
	uURLLabel
	uURL
	uSaveURL
	uFileLabel
	uFiles
	uAdd
	uRemove
	uTaskLabel
	uTask
	uPreviewLabel
	uPreview
	uPrepare
	uCopyOpen
	uReview
	uStatus
	uCopy
	uForget
)
const (
	uRH = 201 + iota
	uRI
	uRL1
	uInput
	uRL2
	uDiff
	uPlan
	uApply
	uCancel
	uRStatus
)

func uiRoot() string {
	if uiRootIndex >= 0 && uiRootIndex < len(uiPrefs.Roots) {
		return uiPrefs.Roots[uiRootIndex]
	}
	return ""
}
func uiInvalidate(msg string) {
	if !uiReady {
		return
	}
	uiBuilt = false
	uiBundle = Bundle{}
	uiSet(uiControls[uPreview], "")
	uiEnable(uiControls[uCopyOpen], false)
	uiEnable(uiControls[uCopy], false)
	uiNote(uiControls[uStatus], msg)
}
func uiFileList() {
	h := uiControls[uFiles]
	uiSend(h, 0x184, 0, 0)
	for _, path := range uiSelected {
		r, e := filepath.Rel(uiRoot(), path)
		if e != nil {
			r = filepath.Base(path)
		}
		uiSend(h, 0x180, 0, uiStr(r))
	}
	uiSet(uiControls[uFileLabel], fmt.Sprintf("Selected files (%d)", len(uiSelected)))
}
func uiUpdateRoots() {
	h := uiControls[uRoots]
	uiSend(h, 0x14b, 0, 0)
	for _, s := range uiPrefs.Roots {
		uiSend(h, 0x143, 0, uiStr(s))
	}
	if uiRootIndex >= 0 {
		uiSend(h, 0x14e, uintptr(uiRootIndex), 0)
	}
	uiEnable(uiControls[uForget], uiRoot() != "")
	uiEnable(uiControls[uAdd], uiRoot() != "")
	uiEnable(uiControls[uReview], uiRoot() != "")
}
func uiPickFolder() (string, error) {
	display := make([]uint16, 260)
	b := uiBrowse{Owner: uiMain, Display: &display[0], Title: uiW("Choose a project folder. Only files you select will be included."), Flags: 0x51}
	pidl := uiCall(uiShell, "SHBrowseForFolderW", uiPtr(&b))
	if pidl == 0 {
		return "", nil
	}
	defer uiCall(uiOLE, "CoTaskMemFree", pidl)
	buf := make([]uint16, 32768)
	proc := uiShell.NewProc("SHGetPathFromIDListEx")
	if proc.Find() == nil {
		ok, _, _ := proc.Call(pidl, uiPtr(&buf[0]), uintptr(len(buf)), 0)
		if ok != 0 {
			return syscall.UTF16ToString(buf), nil
		}
	}
	if uiCall(uiShell, "SHGetPathFromIDListW", pidl, uiPtr(&buf[0])) == 0 {
		return "", errors.New("Choose a local filesystem folder.")
	}
	return syscall.UTF16ToString(buf), nil
}
func uiChooseFiles(root string) ([]string, error) {
	buf := make([]uint16, 65536)
	f := utf16.Encode([]rune("Source and text files\x00*.*\x00\x00"))
	v := uiOpenFile{Owner: uiMain, Filter: &f[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)), InitialDir: uiW(root), Title: uiW("Select project files (Ctrl or Shift for multiple)"), Flags: 0x02000000 | 0x80000 | 0x1000 | 0x800 | 0x200 | 0x8 | 0x4}
	v.Size = uint32(unsafe.Sizeof(v))
	if uiCall(uiDialog, "GetOpenFileNameW", uiPtr(&v)) == 0 {
		code := uiCall(uiDialog, "CommDlgExtendedError")
		if code != 0 {
			return nil, fmt.Errorf("File picker failed (code %x). Select fewer files or shorter paths.", code)
		}
		return nil, nil
	}
	var parts []string
	for i := 0; i < len(buf) && buf[i] != 0; {
		j := i
		for j < len(buf) && buf[j] != 0 {
			j++
		}
		parts = append(parts, syscall.UTF16ToString(buf[i:j]))
		i = j + 1
	}
	if len(parts) < 2 {
		return parts, nil
	}
	res := make([]string, 0, len(parts)-1)
	for _, name := range parts[1:] {
		res = append(res, filepath.Join(parts[0], name))
	}
	return res, nil
}
func uiClipboard(s string) error {
	b, e := syscall.UTF16FromString(uiLines(s))
	if e != nil {
		return e
	}
	if uiCall(uiUser, "OpenClipboard", uiMain) == 0 {
		return errors.New("Clipboard is busy. Close the other clipboard app and retry.")
	}
	defer uiCall(uiUser, "CloseClipboard")
	mem := uiCall(uiKernel, "GlobalAlloc", 2, uintptr(2*len(b)))
	if mem == 0 {
		return errors.New("Cannot allocate clipboard memory.")
	}
	p := uiCall(uiKernel, "GlobalLock", mem)
	if p == 0 {
		uiCall(uiKernel, "GlobalFree", mem)
		return errors.New("Cannot lock clipboard memory.")
	}
	uiCall(uiKernel, "RtlMoveMemory", p, uiPtr(&b[0]), uintptr(2*len(b)))
	uiCall(uiKernel, "GlobalUnlock", mem)
	if uiCall(uiUser, "EmptyClipboard") == 0 || uiCall(uiUser, "SetClipboardData", 13, mem) == 0 {
		uiCall(uiKernel, "GlobalFree", mem)
		return errors.New("Could not set clipboard data.")
	}
	return nil
}
func uiSaveDest() (string, error) {
	s, e := ValidateDotURL(strings.TrimSpace(uiText(uiControls[uURL])))
	if e != nil {
		return "", e
	}
	next := uiPrefs
	next.DotURL = s
	if e = SaveSettings(next); e != nil {
		return "", e
	}
	uiPrefs = next
	uiSet(uiControls[uURL], s)
	return s, nil
}
func uiOpen(s string) error {
	if r := uiCall(uiShell, "ShellExecuteW", uiMain, uiStr("open"), uiStr(s), 0, 0, 1); r <= 32 {
		return errors.New("Clipboard is ready, but Windows could not open the link. Open your Dot manually and paste.")
	}
	return nil
}
func uiMainInit(h uintptr) {
	uiMain = h
	add := func(id int, cl, txt string, st, ex uintptr) { uiControls[id] = uiCtl(h, cl, txt, st, ex, id) }
	label := func(id int, txt string) { add(id, "STATIC", txt, 0x80, 0) }
	button := func(id int, txt string) { add(id, "BUTTON", txt, 0x10000, 0) }
	edit := func(id int, st uintptr) { add(id, "EDIT", "", st|0x10000, 0x200) }
	label(uHeading, "Dot Workspace")
	uiSend(uiControls[uHeading], 0x30, uiTitle, 1)
	label(uSubtitle, "Local project  /  review the brief  /  hand off to your own Dot")
	label(uRootLabel, "Workspace folder")
	add(uRoots, "COMBOBOX", "", 0x10000|0x200000|3, 0)
	button(uFolder, "Open folder…")
	button(uForget, "Forget")
	label(uURLLabel, "Your Dot link")
	edit(uURL, 0x80)
	uiSet(uiControls[uURL], uiPrefs.DotURL)
	uiSend(uiControls[uURL], 0x1501, 0, uiStr("Paste your https://chatgpt.com/dots link"))
	uiSend(uiControls[uURL], 0xc5, 4096, 0)
	button(uSaveURL, "Save link")
	label(uFileLabel, "Selected files (0)")
	add(uFiles, "LISTBOX", "", 0x10000|0x200000|0x1|0x100, 0x200)
	button(uAdd, "Add files…")
	button(uRemove, "Remove")
	label(uTaskLabel, "Task for Dot")
	edit(uTask, 0x200000|4|0x40|0x1000)
	uiSend(uiControls[uTask], 0xc5, 65536, 0)
	label(uPreviewLabel, "Preview · exactly what gets copied")
	edit(uPreview, 0x200000|0x800|4|0x40)
	uiSend(uiControls[uPreview], 0xc5, 8*1024*1024, 0)
	button(uPrepare, "1. Prepare preview")
	button(uCopy, "Copy only")
	button(uCopyOpen, "2. Copy + open Dot")
	button(uReview, "Review Dot’s edits…")
	label(uStatus, "Open a workspace folder to start. Only selected files are included.")
	uiUpdateRoots()
	uiEnable(uiControls[uCopyOpen], false)
	uiEnable(uiControls[uCopy], false)
	uiReady = true
}
func uiLayout(h uintptr) {
	var r uiRect
	uiCall(uiUser, "GetClientRect", h, uiPtr(&r))
	w, H := uiUnits(int(r.R)), uiUnits(int(r.B))
	x := 20
	right := w - x
	gap := 16
	left := (w - 2*x - gap) * 46 / 100
	rx := x + left + gap
	rw := right - rx
	move := func(id, x, y, w, h int) { uiMove(uiControls[id], x, y, w, h) }
	move(uHeading, x, 10, w-2*x, 39)
	move(uSubtitle, x, 51, w-2*x, 22)
	move(uRootLabel, x, 82, 120, 21)
	move(uRoots, x, 105, w-2*x-182, 250)
	move(uFolder, right-174, 104, 101, 28)
	move(uForget, right-67, 104, 67, 28)
	move(uURLLabel, x, 143, 92, 24)
	move(uURL, x+96, 139, w-2*x-190, 27)
	move(uSaveURL, right-86, 138, 86, 29)
	top := 193
	bottom := H - 94
	area := bottom - top
	listH := (area - 83) * 42 / 100
	if listH < 45 {
		listH = 45
	}
	move(uFileLabel, x, top-21, left, 20)
	move(uFiles, x, top, left, listH)
	move(uAdd, x, top+listH+4, 98, 27)
	move(uRemove, x+104, top+listH+4, 83, 27)
	taskY := top + listH + 58
	move(uTaskLabel, x, taskY-21, left, 20)
	move(uTask, x, taskY, left, bottom-taskY)
	move(uPreviewLabel, rx, top-21, rw, 20)
	move(uPreview, rx, top, rw, bottom-top)
	move(uPrepare, x, bottom+10, 134, 32)
	move(uCopy, x+141, bottom+10, 78, 32)
	move(uCopyOpen, x+226, bottom+10, 149, 32)
	move(uReview, right-159, bottom+10, 159, 32)
	move(uStatus, x, bottom+51, w-2*x, 40)
}
func uiAct(id, code int) {
	switch id {
	case uTask:
		if code == 0x300 {
			uiInvalidate("Task changed. Prepare a new preview before copying.")
		}
		return
	case uRoots:
		if code != 1 {
			return
		}
		ix := int(int32(uiSend(uiControls[uRoots], 0x147, 0, 0)))
		if ix >= 0 && ix < len(uiPrefs.Roots) && ix != uiRootIndex {
			uiRootIndex = ix
			uiSelected = nil
			uiFileList()
			uiInvalidate("Workspace changed. Select files from this folder.")
		}
		return
	}
	if code != 0 {
		return
	}
	switch id {
	case uFolder:
		p, e := uiPickFolder()
		if e != nil {
			uiErr(uiMain, e)
			return
		}
		if p == "" {
			return
		}
		idx := -1
		for i, v := range uiPrefs.Roots {
			if strings.EqualFold(v, p) {
				idx = i
				break
			}
		}
		if idx < 0 {
			next := uiPrefs
			next.Roots = append(append([]string{}, next.Roots...), p)
			if e = SaveSettings(next); e != nil {
				uiErr(uiMain, e)
				return
			}
			uiPrefs = next
			idx = len(next.Roots) - 1
		}
		uiRootIndex = idx
		uiSelected = nil
		uiFileList()
		uiUpdateRoots()
		uiInvalidate("Workspace opened. Add only the files needed for this task.")
	case uForget:
		if uiRoot() == "" {
			return
		}
		if uiMsg(uiMain, "Forget this workspace path? Your files will not be modified.", 0x24) != 6 {
			return
		}
		next := uiPrefs
		next.Roots = append(append([]string{}, next.Roots[:uiRootIndex]...), next.Roots[uiRootIndex+1:]...)
		if e := SaveSettings(next); e != nil {
			uiErr(uiMain, e)
			return
		}
		uiPrefs = next
		uiRootIndex = -1
		if len(next.Roots) > 0 {
			uiRootIndex = 0
		}
		uiSelected = nil
		uiFileList()
		uiUpdateRoots()
		uiInvalidate("Workspace forgotten. No project files were changed.")
	case uSaveURL:
		_, e := uiSaveDest()
		if e != nil {
			uiErr(uiMain, e)
			return
		}
		uiNote(uiControls[uStatus], "Dot link saved on this computer.")
	case uAdd:
		if uiRoot() == "" {
			return
		}
		paths, e := uiChooseFiles(uiRoot())
		if e != nil {
			uiErr(uiMain, e)
			return
		}
		if len(paths) == 0 {
			return
		}
		for _, p := range paths {
			rel, e := filepath.Rel(uiRoot(), p)
			if e != nil || !filepath.IsLocal(rel) {
				uiErr(uiMain, errors.New("Select files inside the current workspace folder."))
				return
			}
		}
		for _, p := range paths {
			seen := false
			for _, old := range uiSelected {
				if strings.EqualFold(p, old) {
					seen = true
					break
				}
			}
			if !seen {
				uiSelected = append(uiSelected, p)
			}
		}
		uiFileList()
		uiInvalidate("Selection updated. Prepare the preview to check the contents.")
	case uRemove:
		i := int(int32(uiSend(uiControls[uFiles], 0x188, 0, 0)))
		if i < 0 || i >= len(uiSelected) {
			return
		}
		uiSelected = append(uiSelected[:i], uiSelected[i+1:]...)
		uiFileList()
		uiInvalidate("File removed from the brief, not from disk.")
	case uPrepare:
		if uiRoot() == "" {
			uiErr(uiMain, errors.New("Open a workspace folder first."))
			return
		}
		b, e := BuildBundle(uiRoot(), uiText(uiControls[uTask]), uiSelected)
		if e != nil {
			uiInvalidate("Could not prepare this selection.")
			uiErr(uiMain, e)
			return
		}
		uiBundle = b
		uiBuilt = true
		uiSet(uiControls[uPreview], uiLines(b.Text))
		uiEnable(uiControls[uCopyOpen], true)
		uiEnable(uiControls[uCopy], true)
		uiNote(uiControls[uStatus], fmt.Sprintf("Ready: %d files. Review the preview for secrets. Nothing has been sent.", len(b.Names)))
	case uCopy, uCopyOpen:
		if !uiBuilt {
			return
		}
		var dest string
		var e error
		if id == uCopyOpen {
			dest, e = uiSaveDest()
			if e != nil {
				uiErr(uiMain, e)
				return
			}
		}
		if e = uiClipboard(uiBundle.Text); e != nil {
			uiErr(uiMain, e)
			return
		}
		uiCopiedRoot = uiRoot()
		uiCopiedNames = append([]string{}, uiBundle.Names...)
		if id == uCopyOpen {
			if e = uiOpen(dest); e != nil {
				uiErr(uiMain, e)
				return
			}
		}
		uiNote(uiControls[uStatus], "Copied. In your Dot, paste (Ctrl+V), review, and send. Nothing was sent automatically.")
	case uReview:
		if uiRoot() != "" {
			uiShowReview()
		}
	}
}

var uiCopiedRoot string
var uiCopiedNames []string

func uiShowReview() {
	if uiReview != 0 {
		uiCall(uiUser, "SetForegroundWindow", uiReview)
		return
	}
	if !strings.EqualFold(uiCopiedRoot, uiRoot()) || len(uiCopiedNames) == 0 {
		uiMsg(uiMain, "First prepare and copy a task with the files you want Dot to edit. Only files included in that handoff can be changed.", 0x40)
		return
	}
	var r uiRect
	uiCall(uiUser, "GetWindowRect", uiMain, uiPtr(&r))
	uiChangeReady = false
	uiChanges = ChangeSet{}
	h := uiCall(uiUser, "CreateWindowExW", 0x10000, uiStr(uiReviewClass), uiStr("Review Dot’s edits  ·  Dot Workspace"), 0x00cf0000, uiSigned(int(r.L)+uiS(15)), uiSigned(int(r.T)+uiS(15)), uintptr(int(r.R-r.L)), uintptr(int(r.B-r.T)), uiMain, 0, uiInstance, 0)
	if h == 0 {
		uiErr(uiMain, errors.New("Could not open the review window."))
		return
	}
	uiEnable(uiMain, false)
	uiCall(uiUser, "ShowWindow", h, 5)
	uiCall(uiUser, "SetFocus", uiReviewControls[uInput])
}
func uiReviewInit(h uintptr) {
	uiReview = h
	add := func(id int, cl, txt string, st, ex uintptr) { uiReviewControls[id] = uiCtl(h, cl, txt, st, ex, id) }
	add(uRH, "STATIC", "Review changes", 0x80, 0)
	uiSend(uiReviewControls[uRH], 0x30, uiTitle, 1)
	add(uRI, "STATIC", "Paste the JSON object returned by Dot. Nothing is written until you confirm Apply.", 0x80, 0)
	add(uRL1, "STATIC", "Dot’s reply (JSON only)", 0x80, 0)
	add(uInput, "EDIT", "", 0x10000|0x200000|4|0x40|0x1000, 0x200)
	uiSend(uiReviewControls[uInput], 0xc5, 2*1024*1024, 0)
	add(uRL2, "STATIC", "Before / after preview", 0x80, 0)
	add(uDiff, "EDIT", "", 0x10000|0x200000|0x800|4|0x40, 0x200)
	uiSend(uiReviewControls[uDiff], 0xc5, 16*1024*1024, 0)
	add(uPlan, "BUTTON", "1. Check changes", 0x10000, 0)
	add(uApply, "BUTTON", "2. Apply reviewed edits", 0x10000, 0)
	add(uCancel, "BUTTON", "Close", 0x10000, 0)
	add(uRStatus, "STATIC", "Only existing files from the handoff can be replaced. No commands run.", 0x80, 0)
	uiEnable(uiReviewControls[uApply], false)
}
func uiReviewLayout(h uintptr) {
	var r uiRect
	uiCall(uiUser, "GetClientRect", h, uiPtr(&r))
	w, H := uiUnits(int(r.R)), uiUnits(int(r.B))
	x := 20
	right := w - x
	left := (w - 2*x - 16) * 40 / 100
	rx := x + left + 16
	move := func(id, x, y, w, k int) { uiMove(uiReviewControls[id], x, y, w, k) }
	move(uRH, x, 12, w-2*x, 39)
	move(uRI, x, 54, w-2*x, 35)
	move(uRL1, x, 100, left, 22)
	move(uRL2, rx, 100, right-rx, 22)
	move(uInput, x, 125, left, H-218)
	move(uDiff, rx, 125, right-rx, H-218)
	move(uPlan, x, H-80, 147, 32)
	move(uApply, x+154, H-80, 173, 32)
	move(uCancel, right-76, H-80, 76, 32)
	move(uRStatus, x, H-38, w-2*x, 32)
}
func uiReviewCmd(id, code int) {
	switch id {
	case uInput:
		if code == 0x300 {
			uiChangeReady = false
			uiChanges = ChangeSet{}
			uiEnable(uiReviewControls[uApply], false)
			uiSet(uiReviewControls[uDiff], "")
			uiSet(uiReviewControls[uRStatus], "Check the updated reply before applying.")
		}
		return
	}
	if code != 0 {
		return
	}
	switch id {
	case uCancel:
		uiCall(uiUser, "SendMessageW", uiReview, 0x10, 0, 0)
	case uPlan:
		uiChangeReady = false
		uiChanges = ChangeSet{}
		uiSet(uiReviewControls[uDiff], "")
		uiEnable(uiReviewControls[uApply], false)
		p, e := PrepareSelectedChanges(uiRoot(), uiText(uiReviewControls[uInput]), uiCopiedNames)
		if e != nil {
			uiErr(uiReview, e)
			return
		}
		for _, name := range p.Paths() {
			ok := false
			for _, allow := range uiCopiedNames {
				if strings.EqualFold(name, allow) {
					ok = true
					break
				}
			}
			if !ok {
				uiErr(uiReview, fmt.Errorf("%s was not included in the copied task. No edits are available to apply.", name))
				return
			}
		}
		uiChanges = p
		uiChangeReady = true
		uiSet(uiReviewControls[uDiff], uiLines(p.Preview))
		uiEnable(uiReviewControls[uApply], true)
		uiSet(uiReviewControls[uRStatus], "Review every before/after pair. Apply will ask for confirmation.")
	case uApply:
		if !uiChangeReady {
			return
		}
		names := uiChanges.Paths()
		if uiMsg(uiReview, "Replace the contents of these files on disk?\n\n"+strings.Join(names, "\n")+"\n\nKeep a backup or commit if you need to undo this.", 0x124) != 6 {
			return
		}
		e := ApplyChanges(uiChanges)
		uiChangeReady = false
		uiChanges = ChangeSet{}
		uiEnable(uiReviewControls[uApply], false)
		if e != nil {
			uiSet(uiReviewControls[uRStatus], "Apply stopped. Inspect the reported file status and prepare a fresh preview.")
			uiErr(uiReview, e)
			return
		}
		uiCopiedNames = nil
		uiCopiedRoot = ""
		uiInvalidate("Edits applied. Prepare a fresh brief before sending more work.")
		uiSet(uiReviewControls[uRStatus], fmt.Sprintf("Applied %d reviewed edit(s) to disk. No commands executed.", len(names)))
		uiEnable(uiReviewControls[uPlan], false)
		uiEnable(uiReviewControls[uInput], false)
	}
}
func uiProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 1:
		uiMainInit(h)
		return 0
	case 5:
		if uiRegular != 0 && uiControls[uStatus] != 0 {
			uiLayout(h)
		}
		return 0
	case 0x24:
		size := uiPoint{int32(uiS(710)), int32(uiS(530))}
		uiCall(uiKernel, "RtlMoveMemory", lp+unsafe.Offsetof(uiMinmax{}.MinTrack), uiPtr(&size), unsafe.Sizeof(size))
		return 0
	case 0x111:
		uiAct(int(wp&0xffff), int((wp>>16)&0xffff))
		return 0
	case 2:
		uiCall(uiUser, "PostQuitMessage", 0)
		return 0
	}
	return uiCall(uiUser, "DefWindowProcW", h, msg, wp, lp)
}
func uiRProc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 1:
		uiReviewInit(h)
		return 0
	case 5:
		if uiReviewControls[uRStatus] != 0 {
			uiReviewLayout(h)
		}
		return 0
	case 0x24:
		size := uiPoint{int32(uiS(650)), int32(uiS(430))}
		uiCall(uiKernel, "RtlMoveMemory", lp+unsafe.Offsetof(uiMinmax{}.MinTrack), uiPtr(&size), unsafe.Sizeof(size))
		return 0
	case 0x111:
		uiReviewCmd(int(wp&0xffff), int((wp>>16)&0xffff))
		return 0
	case 0x10:
		uiEnable(uiMain, true)
		uiCall(uiUser, "DestroyWindow", h)
		uiCall(uiUser, "SetForegroundWindow", uiMain)
		return 0
	case 2:
		uiReview = 0
		uiReviewControls = map[int]uintptr{}
		uiChanges = ChangeSet{}
		uiChangeReady = false
		return 0
	}
	return uiCall(uiUser, "DefWindowProcW", h, msg, wp, lp)
}

// --ui-smoke exercises actual Win32 controls against a temp workspace. It does not
// access user settings, use the clipboard, or launch a browser.
func uiSmokeNative() error {
	root, e := os.MkdirTemp("", "dotworkspace-ui-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(root)
	file := filepath.Join(root, "hello.txt")
	if e = os.WriteFile(file, []byte("old"), 0600); e != nil {
		return e
	}
	uiPrefs = Settings{Roots: []string{root}, DotURL: DefaultDotURL}
	uiRootIndex = 0
	uiSelected = []string{file}
	uiUpdateRoots()
	uiFileList()
	uiSet(uiControls[uTask], "Improve the greeting.")
	uiAct(uPrepare, 0)
	if !uiBuilt || !strings.Contains(uiText(uiControls[uPreview]), "hello.txt") {
		return errors.New("native preview not built")
	}
	uiCopiedRoot = root
	uiCopiedNames = append([]string{}, uiBundle.Names...)
	uiShowReview()
	if uiReview == 0 {
		return errors.New("review window unavailable")
	}
	defer uiCall(uiUser, "SendMessageW", uiReview, 0x10, 0, 0)
	uiSet(uiReviewControls[uInput], `{"files":[{"path":"hello.txt","before":"old","after":"new"}]}`)
	uiReviewCmd(uPlan, 0)
	if !uiChangeReady || !strings.Contains(uiText(uiReviewControls[uDiff]), "AFTER") {
		return errors.New("review diff missing")
	}
	uiSmokeAnswer = 7
	uiReviewCmd(uApply, 0)
	data, e := os.ReadFile(file)
	if e != nil || string(data) != "old" {
		return errors.New("declined edit changed file")
	}
	uiSmokeAnswer = 6
	uiReviewCmd(uApply, 0)
	uiSmokeAnswer = 7
	data, e = os.ReadFile(file)
	if e != nil || string(data) != "new" {
		return errors.New("confirmed edit did not apply")
	}
	return nil
}
func main() {
	uiSmoke = len(os.Args) == 2 && os.Args[1] == "--ui-smoke"
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	uiCall(uiUser, "SetProcessDPIAware")
	dc := uiCall(uiUser, "GetDC", 0)
	if dc != 0 {
		n := int(uiCall(uiGDI, "GetDeviceCaps", dc, 90))
		if n >= 72 && n <= 500 {
			uiDPI = n
		}
		uiCall(uiUser, "ReleaseDC", 0, dc)
	}
	if r := int32(uiCall(uiOLE, "OleInitialize", 0)); r >= 0 {
		defer uiCall(uiOLE, "OleUninitialize")
	}
	uiInstance = uiCall(uiKernel, "GetModuleHandleW", 0)
	uiRegular = uiFont(10, 400)
	uiTitle = uiFont(22, 600)
	defer uiCall(uiGDI, "DeleteObject", uiRegular)
	defer uiCall(uiGDI, "DeleteObject", uiTitle)
	var err error
	if uiSmoke {
		uiPrefs = Settings{DotURL: DefaultDotURL}
	} else {
		uiPrefs, err = LoadSettings()
	}
	if err != nil {
		uiMsg(0, "Could not load preferences. Using defaults.\n\n"+err.Error(), 0x30)
	}
	if len(uiPrefs.Roots) > 0 {
		uiRootIndex = 0
	}
	cursor := uiCall(uiUser, "LoadCursorW", 0, 32512)
	icon := uiCall(uiUser, "LoadIconW", 0, 32512)
	reg := func(name string, cb uintptr) bool {
		wc := uiWndClass{Style: 3, WndProc: cb, Instance: uiInstance, Icon: icon, Cursor: cursor, Brush: 16, ClassName: uiW(name)}
		return uiCall(uiUser, "RegisterClassW", uiPtr(&wc)) != 0
	}
	if !reg(uiMainClass, syscall.NewCallback(uiProc)) || !reg(uiReviewClass, syscall.NewCallback(uiRProc)) {
		uiMsg(0, "Unable to register the desktop window.", 0x10)
		os.Exit(1)
	}
	w, H := uiS(1040), uiS(720)
	var work uiRect
	if uiCall(uiUser, "SystemParametersInfoW", 48, 0, uiPtr(&work), 0) != 0 {
		if a := int(work.R - work.L); w > a {
			w = a
		}
		if a := int(work.B - work.T); H > a {
			H = a
		}
	}
	h := uiCall(uiUser, "CreateWindowExW", 0x10000, uiStr(uiMainClass), uiStr("Dot Workspace"), 0x02cf0000, 0x80000000, 0x80000000, uintptr(w), uintptr(H), 0, 0, uiInstance, 0)
	if h == 0 {
		uiMsg(0, "Unable to open the desktop window.", 0x10)
		os.Exit(1)
	}
	uiCall(uiUser, "ShowWindow", h, 5)
	uiCall(uiUser, "UpdateWindow", h)
	if uiSmoke {
		if e := uiSmokeNative(); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		return
	}
	uiCall(uiUser, "SetFocus", uiControls[uFolder])
	var m uiEvent
	for {
		uiKeep = nil
		g := int32(uiCall(uiUser, "GetMessageW", uiPtr(&m), 0, 0, 0))
		if g <= 0 {
			break
		}
		win := uiMain
		if uiReview != 0 {
			win = uiReview
		}
		if uiCall(uiUser, "IsDialogMessageW", win, uiPtr(&m)) == 0 {
			uiCall(uiUser, "TranslateMessage", uiPtr(&m))
			uiCall(uiUser, "DispatchMessageW", uiPtr(&m))
		}
	}
}
