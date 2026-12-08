package dialog

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNoDialogTool is returned when neither kdialog nor zenity is installed.
var ErrNoDialogTool = errors.New("no dialog helper found: install kdialog or zenity")

type tool int

const (
	toolNone tool = iota
	toolKDialog
	toolZenity
)

// detect prefers kdialog (KDE Plasma) and falls back to zenity.
func detect() (tool, string) {
	if p, err := exec.LookPath("kdialog"); err == nil {
		return toolKDialog, p
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		return toolZenity, p
	}
	return toolNone, ""
}

// run executes the helper and returns trimmed stdout. A helper exit status of 1
// (what both kdialog and zenity use for cancel/No) is reported as ErrCancelled.
func run(bin string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1 {
			return "", ErrCancelled
		}
		return "", fmt.Errorf("%s: %w: %s", filepath.Base(bin), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(stdout.String(), "\n"), nil
}

func firstOf(args ...string) string {
	for _, arg := range args {
		if arg != "" {
			return arg
		}
	}
	return ""
}

func (b *MsgBuilder) message(kind, defTitle string) (bool, error) {
	t, bin := detect()
	title := firstOf(b.Dlg.Title, defTitle)
	switch t {
	case toolKDialog:
		flag := map[string]string{"yesno": "--yesno", "info": "--msgbox", "error": "--error"}[kind]
		_, err := run(bin, "--title", title, flag, b.Msg)
		return err == nil, err
	case toolZenity:
		flag := map[string]string{"yesno": "--question", "info": "--info", "error": "--error"}[kind]
		_, err := run(bin, flag, "--title", title, "--no-markup", "--text", b.Msg)
		return err == nil, err
	}
	return false, ErrNoDialogTool
}

func (b *MsgBuilder) yesNo() bool {
	ok, err := b.message("yesno", "Confirm?")
	if err != nil && !errors.Is(err, ErrCancelled) {
		slog.Warn("yes/no dialog failed", "error", err, "message", b.Msg)
	}
	return ok
}

func (b *MsgBuilder) info() {
	if _, err := b.message("info", "Information"); err != nil {
		slog.Warn("info dialog failed", "error", err, "message", b.Msg)
	}
}

func (b *MsgBuilder) error() {
	if _, err := b.message("error", "Error"); err != nil {
		slog.Warn("error dialog failed", "error", err, "message", b.Msg)
	}
}

func startPath(dir, file string) string {
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	if file != "" {
		return filepath.Join(dir, file)
	}
	if dir != "" && !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	return dir
}

// patterns returns glob patterns ("*.png") for a filter, and whether it matches everything.
func (f FileFilter) patterns() []string {
	var out []string
	for _, e := range f.Extensions {
		if e == "*" {
			return []string{"*"}
		}
		out = append(out, "*."+strings.TrimPrefix(e, "."))
	}
	return out
}

func (b *FileBuilder) fileDialog(multiple, save bool) ([]string, error) {
	t, bin := detect()
	var args []string
	switch t {
	case toolKDialog:
		start := startPath(b.StartDir, b.StartFile)
		if save {
			args = append(args, "--getsavefilename", start)
		} else {
			if multiple {
				args = append(args, "--multiple", "--separate-output")
			}
			args = append(args, "--getopenfilename", start)
		}
		// kdialog takes a single filter string: "*.a *.b|Desc\n*.c|Desc2"
		var fs []string
		for _, f := range b.Filters {
			fs = append(fs, strings.Join(f.patterns(), " ")+"|"+f.Desc)
		}
		args = append(args, strings.Join(fs, "\n"))
		if b.Dlg.Title != "" {
			args = append(args, "--title", b.Dlg.Title)
		}
	case toolZenity:
		args = append(args, "--file-selection")
		if multiple {
			args = append(args, "--multiple", "--separator=\n")
		}
		if save {
			args = append(args, "--save", "--confirm-overwrite")
		}
		if s := startPath(b.StartDir, b.StartFile); s != "" {
			args = append(args, "--filename="+s)
		}
		for _, f := range b.Filters {
			args = append(args, "--file-filter="+f.Desc+" | "+strings.Join(f.patterns(), " "))
		}
		if b.Dlg.Title != "" {
			args = append(args, "--title="+b.Dlg.Title)
		}
	default:
		return nil, ErrNoDialogTool
	}

	out, err := run(bin, args...)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			files = append(files, l)
		}
	}
	if len(files) == 0 {
		return nil, ErrCancelled
	}
	return files, nil
}

func (b *FileBuilder) load() (string, error) {
	f, err := b.fileDialog(false, false)
	if err != nil {
		return "", err
	}
	return f[0], nil
}

func (b *FileBuilder) loadMultiple() ([]string, error) {
	return b.fileDialog(true, false)
}

func (b *FileBuilder) save() (string, error) {
	f, err := b.fileDialog(false, true)
	if err != nil {
		return "", err
	}
	return f[0], nil
}

func (b *DirectoryBuilder) browse() (string, error) {
	t, bin := detect()
	var args []string
	switch t {
	case toolKDialog:
		args = []string{"--getexistingdirectory", startPath(b.StartDir, "")}
		if b.Dlg.Title != "" {
			args = append(args, "--title", b.Dlg.Title)
		}
	case toolZenity:
		args = []string{"--file-selection", "--directory"}
		if s := startPath(b.StartDir, ""); s != "" {
			args = append(args, "--filename="+s)
		}
		if b.Dlg.Title != "" {
			args = append(args, "--title="+b.Dlg.Title)
		}
	default:
		return "", ErrNoDialogTool
	}
	out, err := run(bin, args...)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", ErrCancelled
	}
	return out, nil
}
