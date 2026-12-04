package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Ribco/quinoa-hub/internal/registry"
)

type Index struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Version     int                `json:"version"`
	GeneratedAt string             `json:"generated_at"`
	Packages    []registry.Package `json:"packages"`
}

func main() {
	manifests := flag.String("manifests", "packages/manifests", "Manifest directory")
	output := flag.String("output", "repository/index.json", "Output index")
	privatePath := flag.String("key", "", "Ed25519 private key file")
	flag.Parse()

	entries, err := os.ReadDir(*manifests)
	check(err)

	index := Index{
		Name:        "Quinoa Official Repository",
		Description: "Official software repository for Quinoa Hub",
		Version:     1,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		path := filepath.Join(*manifests, entry.Name())
		data, err := os.ReadFile(path)
		check(err)

		var pkg registry.Package
		check(json.Unmarshal(data, &pkg))
		check(registry.Validate(pkg))

		index.Packages = append(index.Packages, pkg)
	}

	sort.Slice(index.Packages, func(i, j int) bool {
		return index.Packages[i].Name < index.Packages[j].Name
	})

	data, err := json.MarshalIndent(index, "", "  ")
	check(err)
	data = append(data, '\n')

	check(os.MkdirAll(filepath.Dir(*output), 0755))
	check(os.WriteFile(*output, data, 0644))

	fmt.Printf("[OK] Published index with %d package(s): %s\n", len(index.Packages), *output)

	if *privatePath == "" {
		fmt.Println("[INFO] Index was not signed. Supply -key to sign it.")
		return
	}

	keyData, err := os.ReadFile(*privatePath)
	check(err)

	private, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(keyData)))
	check(err)

	if len(private) != ed25519.PrivateKeySize {
		check(fmt.Errorf("invalid Ed25519 private key"))
	}

	signature := ed25519.Sign(ed25519.PrivateKey(private), data)
	signaturePath := *output + ".sig"
	check(os.WriteFile(signaturePath, []byte(base64.StdEncoding.EncodeToString(signature)+"\n"), 0644))

	fmt.Println("[OK] Signed repository index:", signaturePath)
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "[ERROR]", err)
		os.Exit(1)
	}
}
