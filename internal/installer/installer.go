package installer

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxDownloadSize = 512 << 20
const maxExtractedSize = 1024 << 20

type Manifest struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	URL          string   `json:"url"`
	SHA256       string   `json:"sha256"`
	ArchiveType  string   `json:"archive_type"`
	Dependencies []string `json:"dependencies"`
}

type InstalledPackage struct {
	Name         string    `json:"name"`
	Version      string    `json:"version"`
	InstalledAt  time.Time `json:"installed_at"`
	Path         string    `json:"path"`
	Dependencies []string  `json:"dependencies,omitempty"`
}

type database struct {
	Packages []InstalledPackage `json:"packages"`
}

func root() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".quinoa-hub"), nil
}

func packageNameValid(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z') &&
			!(r >= 'A' && r <= 'Z') &&
			!(r >= '0' && r <= '9') &&
			r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

func databasePath() (string, error) {
	dir, err := root()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "installed.json"), nil
}

func loadDatabase() (database, error) {
	path, err := databasePath()
	if err != nil {
		return database{}, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return database{}, nil
	}
	if err != nil {
		return database{}, err
	}

	var db database
	if err := json.Unmarshal(data, &db); err != nil {
		return database{}, fmt.Errorf("invalid installation database: %w", err)
	}
	return db, nil
}

func saveDatabase(db database) error {
	path, err := databasePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func List() ([]InstalledPackage, error) {
	db, err := loadDatabase()
	return db.Packages, err
}

func recordHistory(action, name, version string) {
	dir, err := root()
	if err != nil {
		return
	}
	_ = os.MkdirAll(dir, 0700)

	entry := map[string]string{
		"action":  action,
		"name":    name,
		"version": version,
		"time":    time.Now().UTC().Format(time.RFC3339),
	}

	data, err := json.Marshal(entry)
	if err != nil {
		return
	}

	f, err := os.OpenFile(filepath.Join(dir, "history.jsonl"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(data, '\n'))
}

func Install(m Manifest) error {
	if !packageNameValid(m.Name) {
		return fmt.Errorf("invalid package name")
	}
	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("package version is missing")
	}
	if m.URL == "" || m.SHA256 == "" {
		return fmt.Errorf("package download URL and SHA256 are required")
	}
	if len(m.SHA256) != 64 {
		return fmt.Errorf("invalid SHA256 checksum")
	}

	switch strings.ToLower(m.ArchiveType) {
	case "zip", "tar.gz":
	default:
		return fmt.Errorf("unsupported archive type: %s", m.ArchiveType)
	}

	dir, err := root()
	if err != nil {
		return err
	}

	packagesDir := filepath.Join(dir, "packages")
	if err := os.MkdirAll(packagesDir, 0700); err != nil {
		return err
	}

	tmp, err := os.MkdirTemp(dir, "install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	client := &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("redirect to non-HTTPS URL refused")
			}
			return nil
		},
	}

	req, err := http.NewRequest("GET", m.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Quinoa-Hub/0.6.0")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %s", resp.Status)
	}
	if resp.ContentLength > maxDownloadSize {
		return fmt.Errorf("download exceeds maximum size")
	}

	archivePath := filepath.Join(tmp, "package.archive")
	out, err := os.Create(archivePath)
	if err != nil {
		return err
	}

	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(out, hash),
		io.LimitReader(resp.Body, maxDownloadSize+1))
	closeErr := out.Close()

	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written > maxDownloadSize {
		return fmt.Errorf("download exceeds maximum size")
	}

	actual := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actual, m.SHA256) {
		return fmt.Errorf("SHA256 verification failed")
	}

	extracted := filepath.Join(tmp, "extracted")
	if err := os.MkdirAll(extracted, 0700); err != nil {
		return err
	}

	switch strings.ToLower(m.ArchiveType) {
	case "zip":
		err = extractZIP(archivePath, extracted)
	case "tar.gz":
		err = extractTarGz(archivePath, extracted)
	}
	if err != nil {
		return fmt.Errorf("archive extraction failed: %w", err)
	}

	target := filepath.Join(packagesDir, m.Name)
	backup := filepath.Join(tmp, "previous")

	db, err := loadDatabase()
	if err != nil {
		return err
	}

	oldIndex := -1
	for i, p := range db.Packages {
		if p.Name == m.Name {
			oldIndex = i
			break
		}
	}

	hadPrevious := false
	if _, err := os.Stat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("cannot preserve previous installation: %w", err)
		}
		hadPrevious = true
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.Rename(extracted, target); err != nil {
		if hadPrevious {
			_ = os.Rename(backup, target)
		}
		return err
	}

	record := InstalledPackage{
		Name:        m.Name,
		Version:     m.Version,
		InstalledAt: time.Now().UTC(),
		Path:        target,
	}

	if oldIndex >= 0 {
		db.Packages[oldIndex] = record
	} else {
		db.Packages = append(db.Packages, record)
	}

	if err := saveDatabase(db); err != nil {
		_ = os.RemoveAll(target)
		if hadPrevious {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("could not save installation database; previous installation restored: %w", err)
	}

	if oldIndex >= 0 {
		recordHistory("upgrade", m.Name, m.Version)
	} else {
		recordHistory("install", m.Name, m.Version)
	}

	return nil
}

func safeDestination(root, name string) (string, error) {
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("absolute archive path refused")
	}

	target := filepath.Join(root, filepath.Clean(filepath.FromSlash(name)))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("archive path traversal refused")
	}
	return target, nil
}

func extractZIP(archive, destination string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()

	var total int64

	for _, file := range reader.File {
		target, err := safeDestination(destination, file.Name)
		if err != nil {
			return err
		}

		if file.FileInfo().Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not allowed")
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}

		total += int64(file.UncompressedSize64)
		if total > maxExtractedSize {
			return fmt.Errorf("extracted archive exceeds size limit")
		}

		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}

		src, err := file.Open()
		if err != nil {
			return err
		}

		dst, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
		if err != nil {
			src.Close()
			return err
		}

		_, copyErr := io.Copy(dst, io.LimitReader(src, maxExtractedSize+1))
		src.Close()
		closeErr := dst.Close()

		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}

	return nil
}

func extractTarGz(archive, destination string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()

	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	var total int64

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target, err := safeDestination(destination, header.Name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}

		case tar.TypeReg, tar.TypeRegA:
			total += header.Size
			if header.Size < 0 || total > maxExtractedSize {
				return fmt.Errorf("extracted archive exceeds size limit")
			}

			if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
				return err
			}

			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
			if err != nil {
				return err
			}

			_, copyErr := io.CopyN(out, tr, header.Size)
			closeErr := out.Close()

			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}

		default:
			return fmt.Errorf("unsupported TAR entry type")
		}
	}

	return nil
}

func Remove(name string) error {
	if !packageNameValid(name) {
		return fmt.Errorf("invalid package name")
	}

	db, err := loadDatabase()
	if err != nil {
		return err
	}

	for _, other := range db.Packages {
		if strings.EqualFold(other.Name, name) {
			continue
		}
		for _, raw := range other.Dependencies {
			dep := raw
			for _, op := range []string{">=", "<=", "!=", "==", ">", "<", "=", "^", "~"} {
				if i := strings.Index(dep, op); i >= 0 {
					dep = dep[:i]
					break
				}
			}
			if strings.EqualFold(strings.TrimSpace(dep), name) {
				return fmt.Errorf("%s is required by installed package %s", name, other.Name)
			}
		}
	}

	dir, err := root()
	if err != nil {
		return err
	}

	for i, pkg := range db.Packages {
		if pkg.Name != name {
			continue
		}

		expected := filepath.Join(dir, "packages", name)
		if filepath.Clean(pkg.Path) != filepath.Clean(expected) {
			return fmt.Errorf("refusing to remove unexpected installation path")
		}

		if err := os.RemoveAll(expected); err != nil {
			return err
		}

		db.Packages = append(db.Packages[:i], db.Packages[i+1:]...)
		if err := saveDatabase(db); err != nil {
			return err
		}

		recordHistory("remove", pkg.Name, pkg.Version)
		return nil
	}

	return fmt.Errorf("package is not installed: %s", name)
}
