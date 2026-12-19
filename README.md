# Dot Workspace

A small, unofficial Windows desktop workbench for coding with your existing ChatGPT Dot. Select the files you want it to see, give it a task, and review its proposed changes before writing anything to disk.

**No OpenAI API key, account tokens, Codex or ChatGPT Work.** This does not turn Dot into a public API, choose Dot's model, or automate your ChatGPT session. You send the prepared task and bring the reply back manually. A ChatGPT account with Dot access is needed for the AI part.

## Quick start

1. Download the Windows x64 ZIP from [Releases](https://github.com/veki34715-create/DotWorkspace/releases), extract it, and open `DotWorkspace.exe`. No installer is needed. The executable is unsigned; verify the checksum and source if Windows shows a warning. Do not disable your security protections.
2. Open a workspace folder and select the source files relevant to a change. Selecting a folder does not share its full contents.
3. Enter a coding task, prepare it, and review the exact text. Copy it, then use **Copy + Open Dot**. In the correct Dot chat, paste the text and send it.
4. Copy the JSON from Dot's response into the app's edit review. Check the original and new text. Apply only changes you approve. Use your normal editor, Git, and tests to validate edits.

Try it offline with the bundled `examples` folder. Choose that folder and select only `hello.js`. Prepare then copy a task (for example, “Change the greeting to Bok”). Paste the contents of `example-reply.json` into the edit review. Check and apply the edit; `hello.js` should now say `console.log("Bok");`. Use a fresh copy of the sample to repeat the demo.

## Privacy and file safety

- The app itself does not upload data, run commands from model output, call the AI API, read browser cookies, or require access to your ChatGPT session.
- It saves workspace paths and the optional Dot bookmark in Windows user configuration. Task text and file contents stay in memory until copied or applied. Your system clipboard/history may retain copied content. Content you paste into ChatGPT leaves your device under ChatGPT's privacy settings.
- It bundles only explicitly selected supported UTF-8 text files (20 files, 128 KiB per file and total). It blocks hidden, reparse-point, known credential, dependency and build paths, plus some recognizable token formats. Secret detection is not comprehensive. Review the preview every time.
- The edit review accepts existing text files, not project creation, deletion, or shell commands. Each edit must match the exact original contents. Keep your work in version control and don't run other programs which change the same files at the same time. Edits are applied one file at a time; if a later file fails, an earlier replacement may already be on disk.
- The default browser destination is the [official Dot entry point](https://chatgpt.com/dots). A user-copied ChatGPT Dot bookmark may be used. No task text or filenames are added to the URL.

## Build from source

Requires Go 1.27.5. No third-party Go modules.

```powershell
go test ./...
go vet ./...
New-Item -ItemType Directory -Force out | Out-Null
go build -trimpath -ldflags="-H windowsgui -s -w" -o out/DotWorkspace.exe .
```

From Linux, cross-compile with `GOOS=windows GOARCH=amd64 CGO_ENABLED=0` set for the build command. Tests exercise the task and edit workflow independently of the Windows UI. This is a desktop companion, not an unattended coding agent.

MIT licensed. Not affiliated with OpenAI.
