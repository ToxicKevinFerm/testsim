// Package updater finds the newest release on GitHub, downloads the build for this system, checks it against the
// release's SHA256SUMS and puts it in place of the running app, which then starts again.
package updater

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Release struct {
	Version string            // Without the v.
	URL     string            // The release page.
	Notes   string            // Markdown.
	Assets  map[string]string // File name -> download URL.
}

var client = &http.Client{Timeout: 10 * time.Minute}

// The newest release of repo, from api (https://api.github.com).
func Latest(api, repo string) (*Release, error) {
	req, _ := http.NewRequest("GET", strings.TrimRight(api, "/")+"/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "WoWSims-Desktop")
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("releases: %s", resp.Status)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	out := &Release{Version: strings.TrimPrefix(rel.TagName, "v"), URL: rel.HTMLURL, Notes: rel.Body, Assets: map[string]string{}}
	for _, a := range rel.Assets {
		out.Assets[a.Name] = a.URL
	}
	return out, nil
}

// The file of a release that holds the app for this system, as tools/package/package.sh names it.
func AssetName(version string) string {
	switch runtime.GOOS {
	case "windows":
		return fmt.Sprintf("WoWSims-%s-windows-x64.zip", version)
	case "darwin":
		return fmt.Sprintf("WoWSims-%s-macos.zip", version)
	default:
		return fmt.Sprintf("WoWSims-%s-linux-x64.tar.gz", version)
	}
}

// What the update replaces: the .exe or binary, or on macOS the .app bundle around it.
func Target() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	if runtime.GOOS == "darwin" {
		app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
		if !strings.HasSuffix(app, ".app") {
			return "", fmt.Errorf("%s is not inside an .app bundle", exe)
		}
		return app, nil
	}
	return exe, nil
}

// Whether this copy of the app can update itself: the release has its file and the folder it lives in takes writes.
func Installable(rel *Release) bool {
	if rel == nil || rel.Assets[AssetName(rel.Version)] == "" || rel.Assets["SHA256SUMS"] == "" {
		return false
	}
	target, err := Target()
	if err != nil {
		return false
	}
	probe := filepath.Join(filepath.Dir(target), ".wowsims-write-test")
	if err := os.WriteFile(probe, nil, 0o644); err != nil {
		return false
	}
	os.Remove(probe)
	return true
}

// Downloads the release's file for this system into dir and checks it against SHA256SUMS. progress gets the bytes so
// far and the total (0 when the server does not say).
func Download(rel *Release, dir string, progress func(done, total int64)) (string, error) {
	name := AssetName(rel.Version)
	sums, err := fetchSums(rel.Assets["SHA256SUMS"])
	if err != nil {
		return "", fmt.Errorf("checksums: %w", err)
	}
	want, ok := sums[name]
	if !ok {
		return "", fmt.Errorf("SHA256SUMS has no line for %s", name)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	resp, err := client.Get(rel.Assets[name])
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.Create(path + ".part")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", werr
			}
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil {
				progress(done, resp.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", rerr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(path + ".part")
		return "", fmt.Errorf("%s does not match its checksum", name)
	}
	return path, os.Rename(path+".part", path)
}

func fetchSums(url string) (map[string]string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New(resp.Status)
	}
	sums := map[string]string{}
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 {
			sums[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return sums, sc.Err()
}

// Puts the downloaded build in place of the running app. The running file is moved aside (Windows cannot
// overwrite a running .exe), Cleanup removes it on the next start. Relaunch then starts the new copy.
func Install(archive string) error {
	target, err := Target()
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		stage := filepath.Join(filepath.Dir(target), ".WoWSims-update")
		os.RemoveAll(stage)
		if err := unzip(archive, stage); err != nil {
			return err
		}
		fresh := filepath.Join(stage, "WoWSims.app")
		if _, err := os.Stat(fresh); err != nil {
			return fmt.Errorf("the download holds no WoWSims.app")
		}
		return swap(target, fresh, target+".old")
	case "windows":
		fresh := target + ".new"
		if err := extractFile(archive, "WoWSims.exe", fresh); err != nil {
			return err
		}
		return swap(target, fresh, target+".old")
	default:
		fresh := target + ".new"
		if err := extractFile(archive, "WoWSims", fresh); err != nil {
			return err
		}
		return swap(target, fresh, target+".old")
	}
}

// Moves target to old and fresh to target, and back again if the second move fails.
func swap(target, fresh, old string) error {
	os.RemoveAll(old)
	if err := os.Rename(target, old); err != nil {
		return fmt.Errorf("moving the running app aside: %w", err)
	}
	if err := os.Rename(fresh, target); err != nil {
		os.Rename(old, target)
		return fmt.Errorf("putting the new app in place: %w", err)
	}
	return nil
}

// Starts the installed copy. The caller quits right after.
func Relaunch() error {
	target, err := Target()
	if err != nil {
		return err
	}
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-n", target).Start()
	}
	cmd := exec.Command(target)
	cmd.Dir = filepath.Dir(target)
	return cmd.Start()
}

// Removes what an update left: the old copy beside the app and the download folder. The old copy may still be
// closing, so it is tried a few times.
func Cleanup(downloads string) {
	target, err := Target()
	if err != nil {
		return
	}
	go func() {
		for i := 0; i < 10; i++ {
			err := os.RemoveAll(target + ".old")
			if err == nil {
				break
			}
			time.Sleep(time.Second)
		}
		os.RemoveAll(filepath.Join(filepath.Dir(target), ".WoWSims-update"))
		os.RemoveAll(downloads)
	}()
}

// Writes the file of the archive whose base name is name to dest, executable.
func extractFile(archive, name, dest string) error {
	if strings.HasSuffix(archive, ".zip") {
		zr, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer zr.Close()
		for _, f := range zr.File {
			if filepath.Base(f.Name) == name && !f.FileInfo().IsDir() {
				rc, err := f.Open()
				if err != nil {
					return err
				}
				defer rc.Close()
				return writeFile(dest, rc, 0o755)
			}
		}
		return fmt.Errorf("the download holds no %s", name)
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return fmt.Errorf("the download holds no %s", name)
		}
		if err != nil {
			return err
		}
		if filepath.Base(h.Name) == name && h.Typeflag == tar.TypeReg {
			return writeFile(dest, tr, 0o755)
		}
	}
}

// Unpacks a zip into dir, keeping file modes, refusing paths that leave dir.
func unzip(archive, dir string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	root, _ := filepath.Abs(dir)
	for _, f := range zr.File {
		p := filepath.Join(root, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(p, root+string(filepath.Separator)) {
			return fmt.Errorf("the download has a path outside its folder: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			rc, err := f.Open()
			if err != nil {
				return err
			}
			link, _ := io.ReadAll(rc)
			rc.Close()
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.Symlink(string(link), p); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFile(p, rc, f.Mode().Perm()|0o600)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeFile(path string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
