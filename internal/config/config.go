package config

import (
"encoding/json"
"fmt"
"os"
"path/filepath"
"sort"
"strings"
)

func path() (string, error) {
dir, err := os.UserConfigDir()
if err != nil {
return "", err
}
return filepath.Join(dir, "quinoa-hub", "config.json"), nil
}

func Load() (map[string]string, error) {
p, err := path()
if err != nil {
return nil, err
}

data, err := os.ReadFile(p)
if os.IsNotExist(err) {
return map[string]string{}, nil
}
if err != nil {
return nil, err
}

values := make(map[string]string)
if err := json.Unmarshal(data, &values); err != nil {
return nil, err
}
return values, nil
}

func Save(values map[string]string) error {
p, err := path()
if err != nil {
return err
}
if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
return err
}

data, err := json.MarshalIndent(values, "", "  ")
if err != nil {
return err
}

tmp := p + ".tmp"
if err := os.WriteFile(tmp, data, 0600); err != nil {
return err
}
return os.Rename(tmp, p)
}

func Get(key string) (string, bool, error) {
values, err := Load()
if err != nil {
return "", false, err
}
value, ok := values[key]
return value, ok, nil
}

func Set(key, value string) error {
key = strings.TrimSpace(key)
if key == "" {
return fmt.Errorf("configuration key is required")
}
values, err := Load()
if err != nil {
return err
}
values[key] = value
return Save(values)
}

func List() (map[string]string, error) {
values, err := Load()
if err != nil {
return nil, err
}
return values, nil
}

func Keys(values map[string]string) []string {
keys := make([]string, 0, len(values))
for key := range values {
keys = append(keys, key)
}
sort.Strings(keys)
return keys
}
