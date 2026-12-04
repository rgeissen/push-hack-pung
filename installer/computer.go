package main

// computer.go: what installing Pung on this computer is the same for on a
// Mac and on a PC (mac_darwin.go, mac_windows.go): the package fetched,
// checked against the checksum pung.live names and unpacked beside the Pung
// that is there; the port; whether a Pung answers.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func macAnswers(port int) (string, bool) {
	if port == 0 {
		return "", false
	}
	c := &http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/status", port))
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	var st struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&st) != nil || !st.OK {
		return "", false
	}
	return st.Version, true
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// freePort: prev where it is free, else 7720 (where pung.live looks first), else the next one that is
func freePort(prev int) int {
	try := []int{}
	if prev >= 1024 {
		try = append(try, prev)
	}
	for p := 7720; p < 7760; p++ {
		try = append(try, p)
	}
	for _, p := range try {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			l.Close()
			return p
		}
	}
	return 7720
}

// unpack: the package (one top folder, pung/) into dir. Nothing in it may point outside.
func unpack(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(h.Name)
		if name == "pung" {
			continue
		}
		if !strings.HasPrefix(name, "pung"+string(filepath.Separator)) || strings.Contains(name, "..") {
			return fmt.Errorf("the package holds %q: not Pung's", h.Name)
		}
		p := filepath.Join(dir, strings.TrimPrefix(name, "pung"+string(filepath.Separator)))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if h.Mode&0o111 != 0 {
				mode = 0o755
			}
			f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if e := f.Close(); err == nil {
				err = e
			}
			if err != nil {
				return err
			}
		default:
			return fmt.Errorf("the package holds %q, which is neither a file nor a folder", h.Name)
		}
	}
}

// counting: what passed, told now and then
type counting struct {
	r    io.Reader
	n    int64
	tell func(int64)
}

func (c *counting) Read(b []byte) (int, error) {
	n, err := c.r.Read(b)
	c.n += int64(n)
	c.tell(c.n)
	return n, err
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// fetchUnpack: a computer's package of a release, downloaded into sup,
// checked and unpacked into sup/.app-new; nothing that runs is touched.
// exe: the program the package must hold.
func fetchUnpack(m *macRelease, sup, exe string, done, total func(int64), say func(string)) (string, error) {
	say("Downloading Pung " + m.Version)
	pkg := filepath.Join(sup, ".pung-download.tar.gz")
	fresh := filepath.Join(sup, ".app-new")
	defer os.Remove(pkg)
	c := &http.Client{Timeout: 30 * time.Minute}
	req, _ := http.NewRequest("GET", m.DownloadURL, nil)
	req.Header.Set("User-Agent", "pung-installer")
	resp, err := c.Do(req)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("download: HTTP %d from %s", resp.StatusCode, m.DownloadURL)
	}
	total(resp.ContentLength)
	f, err := os.Create(pkg)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, sum), &counting{r: resp.Body, tell: done})
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); !strings.EqualFold(got, m.SHA256) {
		return "", errors.New("the download is not the package pung.live names (its checksum differs): nothing was changed")
	}
	say("Unpacking")
	os.RemoveAll(fresh)
	in, err := os.Open(pkg)
	if err != nil {
		return "", err
	}
	err = unpack(in, fresh)
	in.Close()
	if err == nil && !isFile(filepath.Join(fresh, exe)) {
		err = errors.New("the package holds no Pung")
	}
	if err != nil {
		os.RemoveAll(fresh)
		return "", fmt.Errorf("unpack: %w", err)
	}
	return fresh, nil
}

// setPort: the port in a Pung's hack.json
func setPort(app string, port int) {
	hjp := filepath.Join(app, "hack.json")
	var hj map[string]any
	if b, err := os.ReadFile(hjp); err == nil && json.Unmarshal(b, &hj) == nil {
		hj["port"] = port
		if b, err := json.MarshalIndent(hj, "", "  "); err == nil {
			os.WriteFile(hjp, b, 0o644) //nolint:errcheck
		}
	}
}

// portOf: the port in a Pung's hack.json (0: none)
func portOf(app string) int {
	var hj struct {
		Port int `json:"port"`
	}
	if b, err := os.ReadFile(filepath.Join(app, "hack.json")); err == nil {
		json.Unmarshal(b, &hj) //nolint:errcheck
	}
	return hj.Port
}
