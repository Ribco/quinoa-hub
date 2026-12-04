package dependency

import (
"fmt"
"strings"

"github.com/Ribco/quinoa-hub/internal/registry"
)

type Requirement struct {
Name      string
Operator  string
Version   string
}

func ParseRequirement(raw string) (Requirement, error) {
raw = strings.TrimSpace(raw)
operators := []string{">=", "<=", "!=", "==", ">", "<", "=", "^", "~"}

for _, op := range operators {
if i := strings.Index(raw, op); i >= 0 {
name := strings.TrimSpace(raw[:i])
version := strings.TrimSpace(raw[i+len(op):])
if !registry.ValidName(name) || version == "" {
return Requirement{}, fmt.Errorf("invalid dependency requirement: %s", raw)
}
return Requirement{Name: name, Operator: op, Version: version}, nil
}
}

if !registry.ValidName(raw) {
return Requirement{}, fmt.Errorf("invalid dependency requirement: %s", raw)
}
return Requirement{Name: raw, Operator: "*"}, nil
}

func Satisfies(version string, req Requirement) bool {
cmp := registry.CompareVersions(version, req.Version)

switch req.Operator {
case "*":
return true
case "=", "==":
return cmp == 0
case "!=":
return cmp != 0
case ">":
return cmp > 0
case ">=":
return cmp >= 0
case "<":
return cmp < 0
case "<=":
return cmp <= 0
case "^":
if cmp < 0 {
return false
}
return major(version) == major(req.Version)
case "~":
if cmp < 0 {
return false
}
return major(version) == major(req.Version) &&
minor(version) == minor(req.Version)
default:
return false
}
}

func major(v string) string {
parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
if len(parts) == 0 {
return ""
}
return parts[0]
}

func minor(v string) string {
parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
if len(parts) < 2 {
return "0"
}
return parts[1]
}

func Resolve(packages []registry.Package, root string) ([]registry.Package, error) {
return ResolveWithInstalled(packages, root, nil)
}

func ResolveWithInstalled(
packages []registry.Package,
root string,
installed map[string]string,
) ([]registry.Package, error) {
byName := make(map[string]registry.Package)
for _, pkg := range packages {
key := strings.ToLower(pkg.Name)
if old, ok := byName[key]; !ok ||
registry.CompareVersions(pkg.Version, old.Version) > 0 {
byName[key] = pkg
}
}

state := make(map[string]int)
var ordered []registry.Package

var visit func(string, bool) error
visit = func(raw string, isRoot bool) error {
req, err := ParseRequirement(raw)
if err != nil {
return err
}

key := strings.ToLower(req.Name)

if !isRoot {
if version, ok := installed[key]; ok && Satisfies(version, req) {
return nil
}
}

switch state[key] {
case 1:
return fmt.Errorf("dependency cycle detected involving %s", req.Name)
case 2:
return nil
}

pkg, ok := byName[key]
if !ok {
return fmt.Errorf("package not found: %s", req.Name)
}

if !Satisfies(pkg.Version, req) {
return fmt.Errorf(
"version conflict: %s requires %s, but catalog has %s",
req.Name, raw, pkg.Version,
)
}

if err := registry.Validate(pkg); err != nil {
return err
}

state[key] = 1

for _, dep := range pkg.Dependencies {
if err := visit(dep, false); err != nil {
return fmt.Errorf("%s requires %s: %w", pkg.Name, dep, err)
}
}

state[key] = 2
ordered = append(ordered, pkg)
return nil
}

if err := visit(root, true); err != nil {
return nil, err
}

return ordered, nil
}
