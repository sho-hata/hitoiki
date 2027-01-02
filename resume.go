package main

import (
	"bytes"
	"path/filepath"
	"strconv"

	"github.com/sho-hata/osc7577"
)

// resumer uses OSC 7577 to tell the terminal how to start hitoiki again. A nil
// resumer is a no-op (for terminals without OSC 7577 support).
type resumer struct {
	buf      bytes.Buffer
	reporter *osc7577.Reporter
	program  string
}

func newResumer(token osc7577.Token, arg0 string, executable func() (string, error)) *resumer {
	program := resumeProgram(arg0, executable)
	if program == "" {
		return nil
	}
	r := &resumer{program: program}
	r.reporter = &osc7577.Reporter{W: &r.buf, Token: token}
	return r
}

// resumeAction is a message for the terminal that waits for its turn to be
// written.
type resumeAction uint8

const (
	resumeReport resumeAction = iota
	resumeClear
)

// appendAll encodes actions. Call it right before writing: each message carries
// the current time, and the terminal ignores one that arrives too late.
func (r *resumer) appendAll(dst []byte, actions []resumeAction, opts options) []byte {
	for _, a := range actions {
		switch a {
		case resumeReport:
			dst = r.appendReport(dst, opts)
		case resumeClear:
			dst = r.appendClear(dst)
		}
	}
	return dst
}

func (r *resumer) appendReport(dst []byte, opts options) []byte {
	if r == nil {
		return dst
	}
	r.buf.Reset()
	_ = r.reporter.Report(resumeCommand(r.program, opts))
	return append(dst, r.buf.Bytes()...)
}

func (r *resumer) appendClear(dst []byte) []byte {
	if r == nil {
		return dst
	}
	r.buf.Reset()
	_ = r.reporter.Clear()
	return append(dst, r.buf.Bytes()...)
}

// resumeCommand builds the command that starts hitoiki with the same options.
// The scene and weather chosen with keys are not carried over.
// Dir is left empty because hitoiki does not depend on the working directory.
func resumeCommand(program string, opts options) osc7577.Command {
	argv := []string{program}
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
