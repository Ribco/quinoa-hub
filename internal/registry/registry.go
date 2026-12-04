package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Package struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Platforms   []string `json:"platforms"`
	Website     string   `json:"website"`
	URL         string   `json:"url"`
	SHA256      string   `json:"sha256"`
	ArchiveType string   `json:"archive_type"`
}

func Load(directory string) ([]Package, error) {
	files, err := filepath.Glob(filepath.Join(directory, "*.json"))
	if err != nil {
		return nil, err
	}

	var packages []Package

	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}

		var pkg Package
		if err := json.Unmarshal(data, &pkg); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}

		if pkg.Name != "" {
			packages = append(packages, pkg)
		}
	}

	remote, err := FetchRemotePackages()
	if err != nil {
		fmt.Println("Warning: Remote repositories unavailable:", err)
	} else {
		packages = append(packages, remote...)
	}

	return packages, nil
}

func Search(packages []Package, query string) []Package {
	var results []Package
	query = strings.ToLower(query)

	for _, pkg := range packages {
		text := strings.ToLower(pkg.Name + " " + pkg.Description + " " + pkg.Category)
		if strings.Contains(text, query) {
			results = append(results, pkg)
		}
	}

	return results
}

func Find(packages []Package, name string) (Package, bool) {
	for _, pkg := range packages {
		if strings.EqualFold(pkg.Name, name) {
			return pkg, true
		}
	}

	return Package{}, false
}
