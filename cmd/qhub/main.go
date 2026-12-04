package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Ribco/quinoa-hub/internal/config"
	"github.com/Ribco/quinoa-hub/internal/dependency"
	"github.com/Ribco/quinoa-hub/internal/installer"
	"github.com/Ribco/quinoa-hub/internal/registry"
)

const Version = "0.7.0"

func loadPackages() ([]registry.Package, error) {
	return registry.Load("packages/manifests")
}

func installedPackages() ([]installer.InstalledPackage, error) {
	return installer.List()
}

func isInstalled(packages []installer.InstalledPackage, name string) (installer.InstalledPackage, bool) {
	for _, pkg := range packages {
		if strings.EqualFold(pkg.Name, name) {
			return pkg, true
		}
	}
	return installer.InstalledPackage{}, false
}

func supportsPlatform(pkg registry.Package) bool {
	if len(pkg.Platforms) == 0 {
		return true
	}

	current := strings.ToLower(runtime.GOOS)
	arch := strings.ToLower(runtime.GOARCH)

	for _, platform := range pkg.Platforms {
		p := strings.ToLower(platform)
		if p == "all" || p == "any" || p == current || p == arch {
			return true
		}
		if current == "android" && p == "termux" {
			return true
		}
		if current == "linux" && p == "gnu/linux" {
			return true
		}
	}
	return false
}

func installPackage(pkg registry.Package, installed []installer.InstalledPackage, force bool) error {
	if !supportsPlatform(pkg) {
		return fmt.Errorf("%s does not support %s/%s", pkg.Name, runtime.GOOS, runtime.GOARCH)
	}

	current, exists := isInstalled(installed, pkg.Name)
	if exists && !force && registry.CompareVersions(current.Version, pkg.Version) >= 0 {
		fmt.Printf("[SKIP] %s v%s is already installed\n", pkg.Name, current.Version)
		return nil
	}

	if pkg.URL == "" || pkg.SHA256 == "" || pkg.ArchiveType == "" {
		return fmt.Errorf("%s has no downloadable archive configured", pkg.Name)
	}

	action := "Installing"
	if exists {
		action = "Upgrading"
	}

	fmt.Printf("%s %s v%s...\n", action, pkg.Name, pkg.Version)

	err := installer.Install(installer.Manifest{
		Name:         pkg.Name,
		Version:      pkg.Version,
		URL:          pkg.URL,
		SHA256:       pkg.SHA256,
		ArchiveType:  pkg.ArchiveType,
		Dependencies: pkg.Dependencies,
	})
	if err != nil {
		return err
	}

	fmt.Printf("[OK] %s v%s\n", pkg.Name, pkg.Version)
	return nil
}

func installWithDependencies(root string, packages []registry.Package) error {
	installed, err := installedPackages()
	if err != nil {
		return err
	}

	versions := make(map[string]string)
	for _, pkg := range installed {
		versions[strings.ToLower(pkg.Name)] = pkg.Version
	}

	order, err := dependency.ResolveWithInstalled(packages, root, versions)
	if err != nil {
		return err
	}

	var manifests []installer.Manifest
	for _, pkg := range order {
		if current, ok := isInstalled(installed, pkg.Name); ok &&
			registry.CompareVersions(current.Version, pkg.Version) >= 0 {
			fmt.Printf("[SKIP] %s v%s is already installed\n", pkg.Name, current.Version)
			continue
		}

		if !supportsPlatform(pkg) {
			return fmt.Errorf("%s does not support %s/%s", pkg.Name, runtime.GOOS, runtime.GOARCH)
		}

		if pkg.URL == "" || pkg.SHA256 == "" || pkg.ArchiveType == "" {
			return fmt.Errorf("%s has no downloadable archive configured", pkg.Name)
		}

		manifests = append(manifests, installer.Manifest{
			Name:         pkg.Name,
			Version:      pkg.Version,
			URL:          pkg.URL,
			SHA256:       pkg.SHA256,
			ArchiveType:  pkg.ArchiveType,
			Dependencies: pkg.Dependencies,
		})
	}

	if len(manifests) == 0 {
		fmt.Println("Nothing to install.")
		return nil
	}

	fmt.Printf("Starting installation transaction (%d package(s))...\n", len(manifests))
	if err := installer.InstallBatch(manifests); err != nil {
		return err
	}

	fmt.Println("[OK] Installation transaction completed.")
	return nil
}

func showPackages(packages []registry.Package) {
	for _, pkg := range packages {
		fmt.Printf("%-22s v%-12s %s\n", pkg.Name, pkg.Version, pkg.Description)
	}
}

func checkDependents(name string, packages []registry.Package, installed []installer.InstalledPackage) error {
	for _, current := range installed {
		if strings.EqualFold(current.Name, name) {
			continue
		}

		pkg, ok := registry.Find(packages, current.Name)
		if !ok {
			continue
		}

		for _, dep := range pkg.Dependencies {
			if strings.EqualFold(dep, name) {
				return fmt.Errorf("%s is required by installed package %s", name, current.Name)
			}
		}
	}
	return nil
}

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		help()
		return
	}

	switch args[0] {
	case "help", "--help", "-h":
		help()

	case "version", "--version", "-v":
		fmt.Println("Quinoa Hub", Version)

	case "info":
		fmt.Printf("Quinoa Hub %s\nGo: %s\nOS: %s\nArchitecture: %s\n",
			Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)

	case "doctor":
		fmt.Println("Quinoa Hub Diagnostics")
		fmt.Println()

		fmt.Println("[OK] CLI")
		fmt.Printf("[OK] Platform: %s/%s\n", runtime.GOOS, runtime.GOARCH)

		packages, err := loadPackages()
		if err != nil {
			fmt.Println("[FAIL] Registry:", err)
		} else {
			fmt.Printf("[OK] Registry: %d packages\n", len(packages))
		}

		installed, err := installedPackages()
		if err != nil {
			fmt.Println("[FAIL] Installation database:", err)
		} else {
			fmt.Printf("[OK] Installation database: %d packages\n", len(installed))
		}

		repos, err := registry.LoadRepositories()
		if err != nil {
			fmt.Println("[FAIL] Repository configuration:", err)
		} else {
			fmt.Printf("[OK] Repository configuration: %d repositories\n", len(repos.Repositories))
		}

		if os.Getenv("QUINOA_HUB_OFFLINE") == "1" {
			fmt.Println("[INFO] Offline mode enabled")
		}

	case "list":
		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Registry error:", err)
			os.Exit(1)
		}
		fmt.Printf("Available packages: %d\n\n", len(packages))
		showPackages(packages)

	case "search":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: qhub search <query>")
			os.Exit(1)
		}
		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		results := registry.Search(packages, strings.Join(args[1:], " "))
		fmt.Printf("Found %d package(s)\n\n", len(results))
		showPackages(results)

	case "show":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: qhub show <package>")
			os.Exit(1)
		}
		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		pkg, ok := registry.Find(packages, args[1])
		if !ok {
			fmt.Fprintln(os.Stderr, "Package not found:", args[1])
			os.Exit(1)
		}

		fmt.Printf("%s v%s\n\n", pkg.Name, pkg.Version)
		fmt.Println("Description:", pkg.Description)
		fmt.Println("Category:", pkg.Category)
		fmt.Println("Platforms:", strings.Join(pkg.Platforms, ", "))
		fmt.Println("Dependencies:", strings.Join(pkg.Dependencies, ", "))
		fmt.Println("Website:", pkg.Website)
		fmt.Println("Download:", pkg.URL)
		fmt.Println("Archive:", pkg.ArchiveType)

	case "install":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: qhub install <package>")
			os.Exit(1)
		}
		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if _, ok := registry.Find(packages, args[1]); !ok {
			fmt.Fprintln(os.Stderr, "Package not found:", args[1])
			os.Exit(1)
		}
		if err := installWithDependencies(args[1], packages); err != nil {
			fmt.Fprintln(os.Stderr, "Installation failed:", err)
			os.Exit(1)
		}

	case "installed":
		packages, err := installedPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("Installed packages: %d\n\n", len(packages))
		for _, pkg := range packages {
			fmt.Printf("%s v%s\n", pkg.Name, pkg.Version)
		}

	case "remove":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: qhub remove <package>")
			os.Exit(1)
		}

		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		installed, err := installedPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := checkDependents(args[1], packages, installed); err != nil {
			fmt.Fprintln(os.Stderr, "Removal refused:", err)
			os.Exit(1)
		}
		if err := installer.Remove(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("[OK] Removed", args[1])

	case "update":
		fmt.Println("Refreshing repository catalogs...")
		packages, err := registry.RefreshRepositories()
		if err != nil {
			fmt.Println("[WARN]", err)
		}
		fmt.Printf("[OK] Repository refresh finished. %d remote packages available.\n", len(packages))

	case "outdated":
		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		installed, err := installedPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		count := 0
		for _, current := range installed {
			latest, ok := registry.Find(packages, current.Name)
			if ok && registry.CompareVersions(latest.Version, current.Version) > 0 {
				fmt.Printf("%s: %s -> %s\n", current.Name, current.Version, latest.Version)
				count++
			}
		}
		if count == 0 {
			fmt.Println("All installed packages are up to date.")
		} else {
			fmt.Printf("\n%d update(s) available.\n", count)
		}

	case "upgrade":
		packages, err := loadPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		installed, err := installedPackages()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		var targets []string
		for _, current := range installed {
			latest, ok := registry.Find(packages, current.Name)
			if ok && registry.CompareVersions(latest.Version, current.Version) > 0 {
				targets = append(targets, latest.Name)
			}
		}

		if len(targets) == 0 {
			fmt.Println("All installed packages are up to date.")
			return
		}

		for _, name := range targets {
			if err := installWithDependencies(name, packages); err != nil {
				fmt.Fprintf(os.Stderr, "[FAIL] %s: %v\n", name, err)
			}
		}

	case "history":
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		path := home + "/.quinoa-hub/history.jsonl"
		file, err := os.Open(path)
		if os.IsNotExist(err) {
			fmt.Println("No package history yet.")
			return
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer file.Close()

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			var entry map[string]string
			if json.Unmarshal(scanner.Bytes(), &entry) == nil {
				fmt.Printf("%-10s %-22s v%-10s %s\n",
					entry["action"], entry["name"], entry["version"], entry["time"])
			}
		}
		if err := scanner.Err(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

	case "cache":
		if len(args) < 2 || args[1] != "clear" {
			fmt.Fprintln(os.Stderr, "Usage: qhub cache clear")
			os.Exit(1)
		}
		if err := registry.ClearCache(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("[OK] Repository cache cleared.")

	case "config":
		if len(args) < 2 {
			fmt.Println("Usage: qhub config <list|get|set>")
			os.Exit(1)
		}

		switch args[1] {
		case "list":
			values, err := config.List()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			keys := config.Keys(values)
			if len(keys) == 0 {
				fmt.Println("No custom configuration values.")
				return
			}
			for _, key := range keys {
				fmt.Printf("%s = %s\\n", key, values[key])
			}

		case "get":
			if len(args) < 3 {
				fmt.Fprintln(os.Stderr, "Usage: qhub config get <key>")
				os.Exit(1)
			}
			value, ok, err := config.Get(args[2])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if !ok {
				fmt.Fprintln(os.Stderr, "Configuration key not found:", args[2])
				os.Exit(1)
			}
			fmt.Println(value)

		case "set":
			if len(args) < 4 {
				fmt.Fprintln(os.Stderr, "Usage: qhub config set <key> <value>")
				os.Exit(1)
			}
			if err := config.Set(args[2], strings.Join(args[3:], " ")); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println("[OK] Configuration saved.")

		default:
			fmt.Fprintln(os.Stderr, "Unknown config command:", args[1])
			os.Exit(1)
		}

	case "create":
		if len(args) < 2 || !registry.ValidName(args[1]) {
			fmt.Fprintln(os.Stderr, "Usage: qhub create <package-name>")
			os.Exit(1)
		}

		manifestPath := filepath.Join("packages", "manifests", args[1]+".json")
		if _, err := os.Stat(manifestPath); err == nil {
			fmt.Fprintln(os.Stderr, "Manifest already exists:", manifestPath)
			os.Exit(1)
		}

		if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}

		manifest := registry.Package{
			Name:         args[1],
			Version:      "1.0.0",
			Description:  "TODO: describe this package",
			Category:     "utilities",
			Platforms:    []string{"all"},
			Dependencies: []string{},
			Website:      "",
			URL:          "",
			SHA256:       "",
			ArchiveType:  "",
		}

		data, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(manifestPath, append(data, '\n'), 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("[OK] Manifest created:", manifestPath)
		fmt.Println("Edit its description, website, download URL and SHA256 before publishing.")

	case "repo":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "Usage: qhub repo <add|list|remove>")
			os.Exit(1)
		}
		switch args[1] {
		case "add":
			if len(args) < 4 {
				fmt.Fprintln(os.Stderr, "Usage: qhub repo add <name> <index-url>")
				os.Exit(1)
			}
			if err := registry.AddRepository(args[2], args[3]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println("[OK] Repository added:", args[2])

		case "list":
			config, err := registry.LoadRepositories()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if len(config.Repositories) == 0 {
				fmt.Println("No repositories configured.")
				return
			}
			for _, repo := range config.Repositories {
				fmt.Printf("%s - %s\n", repo.Name, repo.URL)
			}

		case "remove":
			if len(args) < 3 {
				fmt.Fprintln(os.Stderr, "Usage: qhub repo remove <name>")
				os.Exit(1)
			}
			if err := registry.RemoveRepository(args[2]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println("[OK] Repository removed:", args[2])

		default:
			fmt.Fprintln(os.Stderr, "Unknown repository command:", args[1])
			os.Exit(1)
		}

	case "validate":
		packages, err := registry.Load("packages/manifests")
		if err != nil {
			fmt.Fprintln(os.Stderr, "Validation failed:", err)
			os.Exit(1)
		}
		fmt.Printf("[OK] %d local package manifest(s) validated.\n", len(packages))

	default:
		fmt.Fprintln(os.Stderr, "Unknown command:", args[0])
		fmt.Println("Run 'qhub help' for available commands.")
		os.Exit(1)
	}

}

func help() {
	fmt.Printf(`
Quinoa Hub %s
Universal Software Ecosystem

Usage:
  qhub <command> [arguments]

Package management:
  list                          Browse packages
  search <query>                Search packages
  show <package>                Package details
  install <package>             Install with dependencies
  remove <package>              Remove a package
  installed                     List installed packages
  outdated                      Check for updates
  upgrade                       Upgrade installed packages
  update                        Refresh repositories
  history                       Installation history\n  create <name>                 Create a package manifest\n  config list                   List configuration\n  config get <key>              Read configuration\n  config set <key> <value>      Set configuration

Repositories and cache:
  repo add <name> <url>         Add a repository
  repo list                     List repositories
  repo remove <name>            Remove a repository
  cache clear                   Clear repository cache

System:
  info                          System information
  doctor                        Diagnostics
  validate                      Validate local manifests
  version                       Version information
  help                          Show help

Offline mode:
  QUINOA_HUB_OFFLINE=1 qhub list

`, Version)
}
