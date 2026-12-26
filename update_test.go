package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// releaseServer simulates a GitHub releases server whose latest tag is latest.
func releaseServer(t *testing.T, latest string, files map[string][]byte) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			http.Redirect(w, r, "/tag/"+latest, http.StatusFound)
			return
		}
		body, ok := files[strings.TrimPrefix(r.URL.Path, "/download/"+latest+"/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func zipOf(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte(body))
	w.Close()
	return buf.Bytes()
}

func tarOf(t *testing.T, name, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	w := tar.NewWriter(gz)
	if err := w.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(body))
	w.Close()
	gz.Close()
	return buf.Bytes()
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		current, latest, want string
		fails                 bool
	}{
		{"v1.0.0", "v1.0.1", "v1.0.1", false},
		{"v1.9.0", "v1.10.0", "v1.10.0", false},
		{"v1.0.0", "v1.0.0", "", false},
		{"v2.0.0", "v1.9.9", "", false},
		{"(devel)", "v1.0.0", "", true},
		{"v1.0.1-0.20261224000000-abcdefabcdef+dirty", "v1.0.0", "", true},
		{"v1.0.0", "v2.0.0-rc.1", "", true},
	} {
		u := &updater{releases: releaseServer(t, c.latest, nil), current: c.current}
		got, err := u.newer()
		if got != c.want || (err != nil) != c.fails {
			t.Errorf("%s → %s: got %q, %v", c.current, c.latest, got, err)
		}
	}
}

func TestUpdateReplacesExecutable(t *testing.T) {
	zipped := func(name string) func(*testing.T, string, string) []byte {
		return func(t *testing.T, directory, body string) []byte { return zipOf(t, directory+"/"+name, body) }
	}
	for _, c := range []struct {
		goos, extension string
		pack            func(t *testing.T, directory, body string) []byte
		tamper          bool
	}{
		{"darwin", ".zip", zipped("hitoiki"), false},
		{"windows", ".zip", zipped("hitoiki.exe"), false},
		{"linux", ".tar.gz", func(t *testing.T, directory, body string) []byte { return tarOf(t, directory+"/hitoiki", body) }, false},
		{"linux", ".tar.gz", func(t *testing.T, directory, body string) []byte { return tarOf(t, directory+"/hitoiki", body) }, true},
	} {
		t.Run(fmt.Sprintf("%s tamper=%t", c.goos, c.tamper), func(t *testing.T) {
			directory := "hitoiki_v1.1.0_" + c.goos + "_arm64"
			archive := c.pack(t, directory, "new")
			sums := fmt.Sprintf("%x  %s\n", sha256.Sum256(archive), directory+c.extension)
			if c.tamper {
				archive = c.pack(t, directory, "bad")
			}
			executable := filepath.Join(t.TempDir(), "hitoiki")
			if err := os.WriteFile(executable, []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			u := &updater{
				releases:   releaseServer(t, "v1.1.0", map[string][]byte{"SHA256SUMS": []byte(sums), directory + c.extension: archive}),
				current:    "v1.0.0",
				executable: executable,
				goos:       c.goos,
				goarch:     "arm64",
				out:        new(bytes.Buffer),
			}
			err := u.update()
			want := "new"
			if c.tamper {
				want = "old"
			}
			if (err != nil) != c.tamper {
				t.Errorf("err = %v", err)
			}
			if got, _ := os.ReadFile(executable); string(got) != want {
				t.Errorf("executable = %q, want %q", got, want)
			}
			if info, err := os.Stat(executable); err != nil || info.Mode().Perm()&0o100 == 0 {
				t.Errorf("not executable: %v, %v", info, err)
			}
			if left, _ := filepath.Glob(filepath.Join(filepath.Dir(executable), ".hitoiki-*")); len(left) > 0 {
				t.Errorf("temporary files left: %v", left)
			}
		})
	}
}

func TestUpdateLeavesHomebrewToBrew(t *testing.T) {
	var ran []string
	u := &updater{
		releases:   releaseServer(t, "v1.1.0", nil),
		current:    "v1.0.0",
		executable: "/opt/homebrew/Cellar/hitoiki/1.0.0/bin/hitoiki",
		out:        new(bytes.Buffer),
		run: func(name string, args ...string) error {
			ran = append(ran, name+" "+strings.Join(args, " "))
			return nil
		},
	}
	if err := u.update(); err != nil {
		t.Fatal(err)
	}
	want := []string{"/opt/homebrew/bin/brew update", "/opt/homebrew/bin/brew upgrade sho-hata/tap/hitoiki"}
	if !reflect.DeepEqual(ran, want) {
		t.Errorf("ran %q, want %q", ran, want)
	}
}

func TestUpdateText(t *testing.T) {
	for _, c := range []struct {
		tag  string
		cols int
		want string
	}{
		{"v1.1.0", 80, "update available: hitoiki -update"},
		{"v1.1.0", 34, "update available: hitoiki -update"},
		{"v1.1.0", 33, ""},
		{"", 80, ""},
	} {
		if got := updateText(c.tag, c.cols); got != c.want {
			t.Errorf("updateText(%q, %d) = %q, want %q", c.tag, c.cols, got, c.want)
		}
	}
}

func TestHUDLinesEndAtBottom(t *testing.T) {
	for _, rows := range []int{1, 5} {
		var out bytes.Buffer
		r := &renderer{out: &out, trueColor: true}
		r.resize(20, rows)
		if err := r.draw(newCanvas(20, rows*2), "notice", "hint"); err != nil {
			t.Fatal(err)
		}
		lineOf := func(row int) (text string) {
			for _, c := range r.prev[row*r.cols : (row+1)*r.cols] {
				if c.char > 0 {
					text += string(c.char)
				}
			}
			return text
		}
		if got := lineOf(rows - 1); got != "hint" {
			t.Errorf("%d rows bottom line = %q, want %q", rows, got, "hint")
		}
		if rows > 1 && lineOf(rows-2) != "notice" {
			t.Errorf("%d rows second-to-last line = %q, want %q", rows, lineOf(rows-2), "notice")
		}
	}
}
