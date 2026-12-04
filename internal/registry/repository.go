package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Repository struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

type RepositoryConfig struct {
	Repositories []Repository `json:"repositories"`
}

type RemoteIndex struct {
	Packages []Package `json:"packages"`
}

func configDirectory() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "quinoa-hub"), nil
}

func configPath() (string, error) {
	dir, err := configDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "repositories.json"), nil
}

func cachePath(name string) (string, error) {
	if !ValidName(name) {
		return "", fmt.Errorf("invalid repository name")
	}
	dir, err := configDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "cache", name+".json"), nil
}

func LoadRepositories() (RepositoryConfig, error) {
	path, err := configPath()
	if err != nil {
		return RepositoryConfig{}, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return RepositoryConfig{Repositories: []Repository{}}, nil
	}
	if err != nil {
		return RepositoryConfig{}, err
	}

	var config RepositoryConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return RepositoryConfig{}, err
	}
	return config, nil
}

func SaveRepositories(config RepositoryConfig) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func validateRepositoryURL(address string) error {
	u, err := url.ParseRequestURI(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("a valid HTTPS URL is required")
	}
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("non-HTTPS redirect refused")
			}
			return nil
		},
	}
}

func fetchIndex(address string) (RemoteIndex, error) {
	if err := validateRepositoryURL(address); err != nil {
		return RemoteIndex{}, err
	}

	req, err := http.NewRequest("GET", address, nil)
	if err != nil {
		return RemoteIndex{}, err
	}
	req.Header.Set("User-Agent", "Quinoa-Hub/0.6.0")
	req.Header.Set("Accept", "application/json")

	resp, err := newHTTPClient().Do(req)
	if err != nil {
		return RemoteIndex{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return RemoteIndex{}, fmt.Errorf("HTTP %s", resp.Status)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20+1))
	if err != nil {
		return RemoteIndex{}, err
	}
	if len(data) > 10<<20 {
		return RemoteIndex{}, fmt.Errorf("repository index exceeds 10 MiB")
	}

	var index RemoteIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return RemoteIndex{}, fmt.Errorf("invalid repository index: %w", err)
	}

	for _, pkg := range index.Packages {
		if err := Validate(pkg); err != nil {
			return RemoteIndex{}, fmt.Errorf("invalid package in repository: %w", err)
		}
	}

	return index, nil
}

func saveCache(name string, index RemoteIndex) error {
	path, err := cachePath(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return err
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadCache(name string) (RemoteIndex, error) {
	path, err := cachePath(name)
	if err != nil {
		return RemoteIndex{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return RemoteIndex{}, err
	}

	var index RemoteIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return RemoteIndex{}, err
	}

	for _, pkg := range index.Packages {
		if err := Validate(pkg); err != nil {
			return RemoteIndex{}, err
		}
	}
	return index, nil
}

func AddRepository(name, address string) error {
	name = strings.TrimSpace(name)
	if !ValidName(name) {
		return fmt.Errorf("invalid repository name")
	}
	if err := validateRepositoryURL(address); err != nil {
		return err
	}

	config, err := LoadRepositories()
	if err != nil {
		return err
	}

	for _, repo := range config.Repositories {
		if strings.EqualFold(repo.Name, name) {
			return fmt.Errorf("repository already exists")
		}
	}

	index, err := fetchIndex(address)
	if err != nil {
		return err
	}

	config.Repositories = append(config.Repositories, Repository{
		Name: name,
		URL:  address,
	})

	if err := SaveRepositories(config); err != nil {
		return err
	}

	if err := saveCache(name, index); err != nil {
		return fmt.Errorf("repository added but cache could not be saved: %w", err)
	}
	return nil
}

func RemoveRepository(name string) error {
	config, err := LoadRepositories()
	if err != nil {
		return err
	}

	for i, repo := range config.Repositories {
		if strings.EqualFold(repo.Name, name) {
			config.Repositories = append(config.Repositories[:i], config.Repositories[i+1:]...)
			return SaveRepositories(config)
		}
	}
	return fmt.Errorf("repository not found: %s", name)
}

func ClearCache() error {
	dir, err := configDirectory()
	if err != nil {
		return err
	}
	return os.RemoveAll(filepath.Join(dir, "cache"))
}

func RefreshRepositories() ([]Package, error) {
	config, err := LoadRepositories()
	if err != nil {
		return nil, err
	}

	var packages []Package
	var failures []string
	offline := os.Getenv("QUINOA_HUB_OFFLINE") == "1"

	for _, repo := range config.Repositories {
		var index RemoteIndex

		if !offline {
			index, err = fetchIndex(repo.URL)
			if err == nil {
				if cacheErr := saveCache(repo.Name, index); cacheErr != nil {
					failures = append(failures, repo.Name+": cache save failed: "+cacheErr.Error())
				}
			} else {
				failures = append(failures, repo.Name+": "+err.Error())
			}
		} else {
			err = fmt.Errorf("offline mode enabled")
		}

		if err != nil {
			cached, cacheErr := loadCache(repo.Name)
			if cacheErr != nil {
				failures = append(failures, repo.Name+": no usable cache")
				continue
			}
			index = cached
		}

		packages = append(packages, index.Packages...)
	}

	if len(failures) > 0 {
		return packages, fmt.Errorf("%s", strings.Join(failures, "; "))
	}
	return packages, nil
}

func FetchRemotePackages() ([]Package, error) {
	return RefreshRepositories()
}
