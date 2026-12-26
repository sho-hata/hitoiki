package main

import (
	"io"
	"path/filepath"
	"strconv"

	"github.com/sho-hata/osc7577"
)

// resumer reports the command that restores the current settings to the
// terminal using OSC 7577. A nil resumer is a no-op (for terminals without
// OSC 7577 support).
type resumer struct {
	reporter *osc7577.Reporter
	program  string
}

func newResumer(out io.Writer, token osc7577.Token, arg0 string, executable func() (string, error)) *resumer {
	program := resumeProgram(arg0, executable)
	if out == nil || program == "" {
		return nil
	}
	return &resumer{
		reporter: &osc7577.Reporter{W: out, Token: token},
		program:  program,
	}
}

func (r *resumer) report(opts options) {
	if r == nil {
		return
	}
	_ = r.reporter.Report(resumeCommand(r.program, opts))
}

func (r *resumer) clear() {
	if r == nil {
		return
	}
	_ = r.reporter.Clear()
}

// resumeCommand builds the command that reproduces opts.
// Dir is left empty because hitoiki does not depend on the working directory.
func resumeCommand(program string, opts options) osc7577.Command {
	argv := []string{
		program,
		"-bg", placeNames[opts.place],
	}
	if opts.kind == kindSnow {
		argv = append(argv, "-snow")
	}
	if opts.thunder {
		argv = append(argv, "-thunder")
	}
	argv = append(argv,
		"-level", strconv.Itoa(opts.level),
		"-wind", strconv.Itoa(opts.wind),
		"-seed", strconv.FormatUint(opts.seed, 10),
	)
	if opts.fps != 0 && opts.fps != defaultFPS {
		argv = append(argv, "-fps", strconv.Itoa(opts.fps))
	}
	if opts.color != "" && opts.color != "auto" {
		argv = append(argv, "-color", opts.color)
	}
	if opts.lang != "" && opts.lang != "auto" {
		argv = append(argv, "-lang", opts.lang)
	}
	return osc7577.Command{Argv: argv}
}

// resumeProgram returns the command name or absolute path used for resuming.
// Bare command names and absolute paths are kept as-is; relative paths are
// resolved to the executable's absolute path.
func resumeProgram(arg0 string, executable func() (string, error)) string {
	if isValidProgram(arg0) {
		return arg0
	}
	if executable != nil {
		if path, err := executable(); err == nil && isValidProgram(path) {
			return path
		}
	}
	if arg0 != "" {
		if abs, err := filepath.Abs(arg0); err == nil && isValidProgram(abs) {
			return abs
		}
	}
	return ""
}

func isValidProgram(p string) bool {
	if p == "" || p == "." || p == ".." {
		return false
	}
	return osc7577.Command{Argv: []string{p}}.Validate() == nil
}
