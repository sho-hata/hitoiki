package main

import (
	"io"
	"path/filepath"
	"strconv"

	"github.com/sho-hata/osc7577"
)

// resumer は OSC 7577 を使って、今の設定で起動し直すコマンドを端末に伝える。
// nil のときは何もしない（端末が OSC 7577 に対応していない場合）。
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

// resumeCommand は opts の状態を再現する起動コマンドを組み立てる。
// 作業ディレクトリには依存しないので Dir は空のままにする。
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

// resumeProgram は再起動に使うコマンド名または絶対パスを返す。
// PATH から引ける名前や絶対パスならそのまま使い、相対パスなら実行ファイルの
// 絶対パスに直す。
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
