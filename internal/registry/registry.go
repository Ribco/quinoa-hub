package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Package struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Category     string   `json:"category"`
	Platforms    []string `json:"platforms"`
	Dependencies []string `json:"dependencies"`
	Website      string   `json:"website"`
	URL          string   `json:"url"`
	SHA256       string   `json:"sha256"`
	ArchiveType  string   `json:"archive_type"`
}

func ValidName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func Validate(pkg Package) error {
	if !ValidName(pkg.Name) {
		return fmt.Errorf("invalid package name %q", pkg.Name)
	}
	if strings.TrimSpace(pkg.Version) == "" {
		return fmt.Errorf("%s: missing version", pkg.Name)
	}
	if strings.TrimSpace(pkg.Description) == "" {
		return fmt.Errorf("%s: missing description", pkg.Name)
	}
	for _, dep := range pkg.Dependencies {
		if !ValidName(dep) {
			return fmt.Errorf("%s: invalid dependency %q", pkg.Name, dep)
		}
		if strings.EqualFold(dep, pkg.Name) {
			return fmt.Errorf("%s: package cannot depend on itself", pkg.Name)
		}
	}
	if pkg.URL != "" {
		if !strings.HasPrefix(pkg.URL, "https://") {
			return fmt.Errorf("%s: download URL must use HTTPS", pkg.Name)
		}
		if len(pkg.SHA256) != 64 {
			return fmt.Errorf("%s: SHA256 must contain 64 characters", pkg.Name)
		}
	}
	if pkg.ArchiveType != "" &&
		pkg.ArchiveType != "zip" &&
		pkg.ArchiveType != "tar.gz" {
		return fmt.Errorf("%s: unsupported archive type", pkg.Name)
	}
	return nil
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

		if err := Validate(pkg); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		packages = append(packages, pkg)
	}

	remote, err := FetchRemotePackages()
	if err != nil {
		fmt.Println("Warning: Remote repositories:", err)
	}
	packages = Merge(packages, remote)

	return packages, nil
}

func Merge(groups ...[]Package) []Package {
	byName := make(map[string]Package)

	for _, group := range groups {
		for _, pkg := range group {
			key := strings.ToLower(pkg.Name)
			if key == "" {
				continue
			}

			current, exists := byName[key]
			if !exists || CompareVersions(pkg.Version, current.Version) > 0 {
				byName[key] = pkg
			}
		}
	}

	result := make([]Package, 0, len(byName))
	for _, pkg := range byName {
		result = append(result, pkg)
	}

	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

func CompareVersions(a, b string) int {
	a = strings.TrimPrefix(strings.TrimSpace(a), "v")
	b = strings.TrimPrefix(strings.TrimSpace(b), "v")

	parse := func(s string) []int {
		parts := strings.Split(s, ".")
		result := make([]int, len(parts))
		for i, part := range parts {
			n := 0
			for _, r := range part {
				if r < '0' || r > '9' {
					break
				}
				n = n*10 + int(r-'0')
			}
			result[i] = n
		}
		return result
	}

	x, y := parse(a), parse(b)
	n := len(x)
	if len(y) > n {
		n = len(y)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(x) {
			av = x[i]
		}
		if i < len(y) {
			bv = y[i]
		}
		if av > bv {
			return 1
		}
		if av < bv {
			return -1
		}
	}
	return 0
}

func Search(packages []Package, query string) []Package {
	var results []Package
	query = strings.ToLower(strings.TrimSpace(query))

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
