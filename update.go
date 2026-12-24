package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	releasesURL   = "https://github.com/sho-hata/hitoiki/releases"
	noUpdateCheck = "HITOIKI_NO_UPDATE_CHECK"
	updateNotice  = "update available: hitoiki -update"
)

// 更新まわりの表示は、-lang によらず英語だけにする。

// updater は新しいリリースを確かめて、実行ファイルを入れ替える。
type updater struct {
	releases     string // リリースページの URL
	current      string // 動いている版。リリースから作ったものでなければ vX.Y.Z の形にならない
	executable   string // 入れ替える実行ファイル。シンボリックリンクは解決しておく
	goos, goarch string
	out          io.Writer
	run          func(name string, args ...string) error
}

func newUpdater() (*updater, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if executable, err = filepath.EvalSymlinks(executable); err != nil {
		return nil, err
	}
	return &updater{
		releases:   releasesURL,
		current:    currentVersion(),
		executable: executable,
		goos:       runtime.GOOS,
		goarch:     runtime.GOARCH,
		out:        os.Stdout,
		run: func(name string, args ...string) error {
			cmd := exec.Command(name, args...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			return cmd.Run()
		},
	}, nil
}

// currentVersion は、go がタグから実行ファイルに埋め込んだ版。
func currentVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

var releaseVersion = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// parseVersion は vX.Y.Z を数にする。開発中のビルドやプレリリースは ok が false になる。
func parseVersion(version string) (numbers []int, ok bool) {
	match := releaseVersion.FindStringSubmatch(version)
	if match == nil {
		return nil, false
	}
	for _, digits := range match[1:] {
		n, err := strconv.Atoi(digits)
		if err != nil {
			return nil, false
		}
		numbers = append(numbers, n)
	}
	return numbers, true
}

// newer は、動いている版より新しいリリースがあればその版を、なければ空文字を返す。
func (u *updater) newer() (string, error) {
	current, ok := parseVersion(u.current)
	if !ok {
		return "", errors.New("this is a development build, so it cannot be updated")
	}
	// API は回数の制限が厳しいので、最新のリリースへの転送先から版を読む
	client := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Head(u.releases + "/latest")
	if err != nil {
		return "", err
	}
	response.Body.Close()
	tag := path.Base(response.Header.Get("Location"))
	latest, ok := parseVersion(tag)
	if !ok {
		return "", fmt.Errorf("could not find the latest release: %s", response.Status)
	}
	if slices.Compare(latest, current) <= 0 {
		return "", nil
	}
	return tag, nil
}

// update は、新しいリリースがあれば入れ替える。
func (u *updater) update() error {
	tag, err := u.newer()
	if err != nil {
		return err
	}
	if tag == "" {
		fmt.Fprintf(u.out, "%s is the latest version\n", u.current)
		return nil
	}
	fmt.Fprintf(u.out, "Updating from %s to %s...\n", u.current, tag)
	// Homebrew で入れたものを直接書き換えると、Homebrew の記録と食い違ってしまう
	if prefix, _, ok := strings.Cut(filepath.ToSlash(u.executable), "/Cellar/"); ok {
		brew := prefix + "/bin/brew"
		if err := u.run(brew, "update"); err != nil {
			return fmt.Errorf("brew update: %w", err)
		}
		if err := u.run(brew, "upgrade", "sho-hata/tap/hitoiki"); err != nil {
			return fmt.Errorf("brew upgrade: %w", err)
		}
		return nil
	}
	binary, err := u.download(tag)
	if err != nil {
		return err
	}
	if err := u.replace(binary); err != nil {
		return err
	}
	fmt.Fprintf(u.out, "Updated to %s\n", tag)
	return nil
}

// download は配布物を取ってきて、SHA256SUMS と照らし合わせてから実行ファイルを取り出す。
func (u *updater) download(tag string) ([]byte, error) {
	extension, name := ".zip", "hitoiki"
	switch u.goos {
	case "linux":
		extension = ".tar.gz"
	case "windows":
		name = "hitoiki.exe"
	}
	directory := fmt.Sprintf("hitoiki_%s_%s_%s", tag, u.goos, u.goarch)
	file := directory + extension

	sums, err := u.fetch(tag, "SHA256SUMS")
	if err != nil {
		return nil, err
	}
	want := checksumOf(sums, file)
	if want == "" {
		return nil, fmt.Errorf("there is no release for this platform: %s", file)
	}
	archive, err := u.fetch(tag, file)
	if err != nil {
		return nil, err
	}
	if sum := fmt.Sprintf("%x", sha256.Sum256(archive)); sum != want {
		return nil, fmt.Errorf("the checksum does not match, so nothing was replaced: %s", file)
	}
	if extension == ".zip" {
		return unzip(archive, directory+"/"+name)
	}
	return untar(archive, directory+"/"+name)
}

func (u *updater) fetch(tag, file string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	response, err := client.Get(u.releases + "/download/" + tag + "/" + file)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", file, response.Status)
	}
	return io.ReadAll(response.Body)
}

func checksumOf(sums []byte, file string) string {
	lines := bufio.NewScanner(bytes.NewReader(sums))
	for lines.Scan() {
		if fields := strings.Fields(lines.Text()); len(fields) == 2 && fields[1] == file {
			return fields[0]
		}
	}
	return ""
}

func unzip(archive []byte, name string) ([]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	file, err := reader.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

func untar(archive []byte, name string) ([]byte, error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	reader := tar.NewReader(unzipped)
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s: %w", name, os.ErrNotExist)
		}
		if err != nil {
			return nil, err
		}
		if header.Name == name {
			return io.ReadAll(reader)
		}
	}
}

// replace は実行ファイルを binary に入れ替える。途中で失敗しても元のファイルが残るよう、
// 同じディレクトリに書き終えてから名前を変える。
func (u *updater) replace(binary []byte) error {
	file, err := os.CreateTemp(filepath.Dir(u.executable), ".hitoiki-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(binary)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Chmod(file.Name(), 0o755); err != nil {
		return err
	}
	if u.goos != "windows" {
		return os.Rename(file.Name(), u.executable)
	}
	// Windows では動いている実行ファイルを上書きも削除もできないが、名前は変えられる。
	// 残った .old は次の更新で上書きする
	old := u.executable + ".old"
	if err := os.Rename(u.executable, old); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), u.executable); err != nil {
		return errors.Join(err, os.Rename(old, u.executable))
	}
	return nil
}

// updateText は新しい版 tag のお知らせ。まだ見つかっていないか、cols に収まらなければ
// 空にする。
func updateText(tag string, cols int) string {
	if tag == "" || hudColumn+textWidth(updateNotice) > cols {
		return ""
	}
	return updateNotice
}

// watchForUpdate は新しい版を裏で 1 回だけ確かめ、あればその版を流す。景色を眺めるのに
// 関係ないので、確かめられなくても何も言わない。
func watchForUpdate(getenv func(string) string) <-chan string {
	found := make(chan string, 1)
	if getenv(noUpdateCheck) != "" {
		return found
	}
	go func() {
		u, err := newUpdater()
		if err != nil {
			return
		}
		if tag, err := u.newer(); err == nil && tag != "" {
			found <- tag
		}
	}()
	return found
}
