package registry

import (
	"encoding/json"
	"fmt"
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

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "quinoa-hub", "repositories.json"), nil
}

func LoadRepositories() (RepositoryConfig, error) {
	path, err := configPath()
	if err != nil {
		return RepositoryConfig{}, err
	}

	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return RepositoryConfig{}, nil
	}
	if err != nil {
		return RepositoryConfig{}, err
	}

	var config RepositoryConfig
	err = json.Unmarshal(data, &config)
	return config, err
}

func SaveRepositories(config RepositoryConfig) error {
	path, err := configPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}

func AddRepository(name, address string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("repository name is required")
	}

	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("a valid HTTPS URL is required")
	}

	config, err := LoadRepositories()
	if err != nil {
		return err
	}

	for _, repo := range config.Repositories {
		if repo.Name == name {
			return fmt.Errorf("repository already exists")
		}
	}

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(address)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}

	var index RemoteIndex
	if err := json.NewDecoder(resp.Body).Decode(&index); err != nil {
		return fmt.Errorf("invalid repository index: %w", err)
	}

	config.Repositories = append(config.Repositories, Repository{
		Name: name,
		URL:  address,
	})

	return SaveRepositories(config)
}

func RemoveRepository(name string) error {
	config, err := LoadRepositories()
	if err != nil {
		return err
	}

	for i, repo := range config.Repositories {
		if repo.Name == name {
			config.Repositories = append(config.Repositories[:i], config.Repositories[i+1:]...)
			return SaveRepositories(config)
		}
	}

	return fmt.Errorf("repository not found: %s", name)
}

func FetchRemotePackages() ([]Package, error) {
	config, err := LoadRepositories()
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: 20 * time.Second}
	var packages []Package

	for _, repo := range config.Repositories {
		req, err := http.NewRequest("GET", repo.URL, nil)
		if err != nil {
			return nil, err
		}

		req.Header.Set("User-Agent", "Quinoa-Hub/0.4.0")

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", repo.Name, err)
		}

		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("%s: HTTP %s", repo.Name, resp.Status)
		}

		var index RemoteIndex
		err = json.NewDecoder(resp.Body).Decode(&index)
		resp.Body.Close()

		if err != nil {
			return nil, err
		}

		packages = append(packages, index.Packages...)
	}

	return packages, nil
}
