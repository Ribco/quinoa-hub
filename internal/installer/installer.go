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

type Manifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	ArchiveType string `json:"archive_type"`
}

type InstalledPackage struct {
	Name        string    `json:"name"`
	Version     string    `json:"version"`
	InstalledAt time.Time `json:"installed_at"`
	Path        string    `json:"path"`
}

type Database struct {
	Packages []InstalledPackage `json:"packages"`
}

func root() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".quinoa-hub"), nil
}

func databasePath() (string, error) {
	dir, err := root()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "installed.json"), nil
}

func loadDatabase() (Database, error) {
	path, err := databasePath()
	if err != nil {
		return Database{}, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Database{}, nil
	}
	if err != nil {
		return Database{}, err
	}

	var db Database
	err = json.Unmarshal(data, &db)
	return db, err
}

func saveDatabase(db Database) error {
	path, err := databasePath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

func safePath(base, name string) (string, error) {
	if filepath.IsAbs(name) {
		return "", fmt.Errorf("absolute archive path rejected")
	}

	target := filepath.Join(base, filepath.Clean(name))
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe archive path rejected: %s", name)
	}

	return target, nil
}

func extractZIP(src, dest string) error {
	reader, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer reader.Close()

	for _, file := range reader.File {
		target, err := safePath(dest, file.Name)
		if err != nil {
			return err
		}

		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}
			continue
		}

		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links are not supported")
		}

		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}

		in, err := file.Open()
		if err != nil {
			return err
		}

		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, file.Mode().Perm()&0755)
		if err != nil {
			in.Close()
			return err
		}

		_, copyErr := io.Copy(out, in)
		in.Close()
		out.Close()

		if copyErr != nil {
			return copyErr
		}
	}

	return nil
}

func extractTAR(src, dest string) error {
	file, err := os.Open(src)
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

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}

		target, err := safePath(dest, header.Name)
		if err != nil {
			return err
		}

		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0755); err != nil {
				return err
			}

		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}

			out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, os.FileMode(header.Mode)&0755)
			if err != nil {
				return err
			}

			_, copyErr := io.Copy(out, tr)
			out.Close()

			if copyErr != nil {
				return copyErr
			}

		default:
			return fmt.Errorf("unsupported archive entry: %s", header.Name)
		}
	}

	return nil
}

func Install(manifest Manifest) error {
	if manifest.Name == "" || manifest.Version == "" {
		return fmt.Errorf("package name and version are required")
	}
	if manifest.URL == "" || manifest.SHA256 == "" {
		return fmt.Errorf("package download URL and SHA256 are required")
	}
	if len(manifest.SHA256) != 64 {
		return fmt.Errorf("invalid SHA256 checksum")
	}

	manifest.SHA256 = strings.ToLower(manifest.SHA256)

	if _, err := hex.DecodeString(manifest.SHA256); err != nil {
		return fmt.Errorf("invalid SHA256 checksum")
	}

	dir, err := root()
	if err != nil {
		return err
	}

	packagesDir := filepath.Join(dir, "packages")
	if err := os.MkdirAll(packagesDir, 0755); err != nil {
		return err
	}

	db, err := loadDatabase()
	if err != nil {
		return err
	}

	for _, pkg := range db.Packages {
		if pkg.Name == manifest.Name {
			return fmt.Errorf("package is already installed")
		}
	}

	fmt.Println("Downloading", manifest.Name, "...")

	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequest("GET", manifest.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Quinoa-Hub/"+manifest.Version)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download failed: HTTP %s", resp.Status)
	}

	tmp, err := os.CreateTemp("", "qhub-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(resp.Body, 512<<20)); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()

	if hex.EncodeToString(hash.Sum(nil)) != manifest.SHA256 {
		return fmt.Errorf("SHA256 verification failed")
	}

	fmt.Println("[OK] SHA256 verified")

	stage, err := os.MkdirTemp(packagesDir, ".install-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	switch strings.ToLower(manifest.ArchiveType) {
	case "zip":
		err = extractZIP(tmp.Name(), stage)
	case "tar.gz":
		err = extractTAR(tmp.Name(), stage)
	default:
		return fmt.Errorf("unsupported archive type: %s", manifest.ArchiveType)
	}
	if err != nil {
		return err
	}

	finalPath := filepath.Join(packagesDir, manifest.Name)
	if _, err := os.Stat(finalPath); err == nil {
		return fmt.Errorf("installation directory already exists")
	}

	if err := os.Rename(stage, finalPath); err != nil {
		return err
	}

	db.Packages = append(db.Packages, InstalledPackage{
		Name:        manifest.Name,
		Version:     manifest.Version,
		InstalledAt: time.Now(),
		Path:        finalPath,
	})

	if err := saveDatabase(db); err != nil {
		os.RemoveAll(finalPath)
		return err
	}

	fmt.Println("[OK] Installed", manifest.Name, manifest.Version)
	fmt.Println("Location:", finalPath)
	return nil
}

func List() ([]InstalledPackage, error) {
	db, err := loadDatabase()
	return db.Packages, err
}

func Remove(name string) error {
	db, err := loadDatabase()
	if err != nil {
		return err
	}

	for i, pkg := range db.Packages {
		if pkg.Name != name {
			continue
		}

		dir, err := root()
		if err != nil {
			return err
		}

		expected := filepath.Join(dir, "packages", name)
		if filepath.Clean(pkg.Path) != filepath.Clean(expected) {
			return fmt.Errorf("refusing to remove unexpected path")
		}

		if err := os.RemoveAll(expected); err != nil {
			return err
		}

		db.Packages = append(db.Packages[:i], db.Packages[i+1:]...)
		if err := saveDatabase(db); err != nil {
			return err
		}

		fmt.Println("[OK] Removed", name)
		return nil
	}

	return fmt.Errorf("package is not installed: %s", name)
}
