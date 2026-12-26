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

// Update-related output is always in English regardless of -lang.

// updater checks for newer releases and replaces the running executable.
type updater struct {
	releases     string // releases page URL
	current      string // running version; non-release builds do not match vX.Y.Z
	executable   string // executable to replace, with symlinks resolved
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

// currentVersion returns the version Go embedded from the module tag.
func currentVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

var releaseVersion = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// parseVersion parses vX.Y.Z into numbers; development and prerelease builds return ok=false.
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

// newer returns the latest release tag if it is newer than the running version, or "".
func (u *updater) newer() (string, error) {
	current, ok := parseVersion(u.current)
	if !ok {
		return "", errors.New("this is a development build, so it cannot be updated")
	}
	// Read the tag from the /releases/latest redirect to avoid tight API rate limits.
	client := &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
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

// update installs a newer release if one is available.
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
	// Overwriting a Homebrew-managed binary directly would put Homebrew's records out of sync.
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

// download fetches the release archive, verifies it against SHA256SUMS, and extracts the binary.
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

// replace swaps the executable with binary by writing to a temp file in the
// same directory and renaming it, leaving the original intact on failure.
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
	// Windows cannot overwrite or delete a running executable, but it can rename it.
	// Any leftover .old file is overwritten on the next update.
	old := u.executable + ".old"
	if err := os.Rename(u.executable, old); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), u.executable); err != nil {
		return errors.Join(err, os.Rename(old, u.executable))
	}
	return nil
}

// updateText returns the update notice for tag, or "" if none was found or it does not fit in cols.
func updateText(tag string, cols int) string {
	if tag == "" || hudColumn+textWidth(updateNotice) > cols {
		return ""
	}
	return updateNotice
}

// watchForUpdate checks for a newer release once in the background and sends its
// tag if found. Errors are silently ignored since they do not affect watching the scene.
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
