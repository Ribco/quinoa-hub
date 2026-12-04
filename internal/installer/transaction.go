package installer

import (
"fmt"
"io"
"os"
"path/filepath"
)

func copyDirectory(source, destination string) error {
return filepath.Walk(source, func(path string, info os.FileInfo, err error) error {
if err != nil {
return err
}

rel, err := filepath.Rel(source, path)
if err != nil {
return err
}
target := filepath.Join(destination, rel)

if info.IsDir() {
return os.MkdirAll(target, info.Mode())
}

if !info.Mode().IsRegular() {
return fmt.Errorf("unsupported file in installation snapshot: %s", path)
}

if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
return err
}

in, err := os.Open(path)
if err != nil {
return err
}
defer in.Close()

out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode())
if err != nil {
return err
}
_, copyErr := io.Copy(out, in)
closeErr := out.Close()
if copyErr != nil {
return copyErr
}
return closeErr
})
}

// InstallBatch restores the complete previous package tree and database
// if any package in the batch fails.
func InstallBatch(manifests []Manifest) error {
if len(manifests) == 0 {
return nil
}

dir, err := root()
if err != nil {
return err
}

if err := os.MkdirAll(dir, 0700); err != nil {
return err
}

snapshot, err := os.MkdirTemp(dir, "transaction-*")
if err != nil {
return err
}
defer os.RemoveAll(snapshot)

packagesDir := filepath.Join(dir, "packages")
snapshotPackages := filepath.Join(snapshot, "packages")

hadPackages := false
if _, err := os.Stat(packagesDir); err == nil {
hadPackages = true
if err := copyDirectory(packagesDir, snapshotPackages); err != nil {
return fmt.Errorf("cannot create package snapshot: %w", err)
}
} else if !os.IsNotExist(err) {
return err
}

dbPath, err := databasePath()
if err != nil {
return err
}
dbData, dbErr := os.ReadFile(dbPath)
hadDatabase := dbErr == nil
if dbErr != nil && !os.IsNotExist(dbErr) {
return dbErr
}

rollback := func() error {
if err := os.RemoveAll(packagesDir); err != nil {
return err
}
if hadPackages {
if err := copyDirectory(snapshotPackages, packagesDir); err != nil {
return err
}
}

if hadDatabase {
tmp := dbPath + ".rollback"
if err := os.WriteFile(tmp, dbData, 0600); err != nil {
return err
}
if err := os.Rename(tmp, dbPath); err != nil {
return err
}
} else {
_ = os.Remove(dbPath)
}
return nil
}

for _, manifest := range manifests {
if err := Install(manifest); err != nil {
if rollbackErr := rollback(); rollbackErr != nil {
return fmt.Errorf(
"installation failed: %v; rollback also failed: %w",
err, rollbackErr,
)
}
return fmt.Errorf("installation failed; previous state restored: %w", err)
}
}

return nil
}
