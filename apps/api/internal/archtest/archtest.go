package archtest

import (
	"fmt"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Graph maps a package import path to the import paths it imports.
type Graph map[string][]string

// Violation is one import that breaks a boundary rule.
type Violation struct{ From, To, Reason string }

func (v Violation) Error() string { return fmt.Sprintf("%s imports %s: %s", v.From, v.To, v.Reason) }

// Load builds the import graph of all non-test packages under dir.
func Load(dir string) (Graph, error) {
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedImports, Dir: dir}, "./...")
	if err != nil {
		return nil, err
	}
	g := Graph{}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			return nil, fmt.Errorf("load %s: %w", p.PkgPath, p.Errors[0])
		}
		for imp := range p.Imports {
			g[p.PkgPath] = append(g[p.PkgPath], imp)
		}
		if _, ok := g[p.PkgPath]; !ok {
			g[p.PkgPath] = nil
		}
	}
	return g, nil
}

// Check returns every import in g that breaks the rules of ADR-0002,
// ADR-0003 and ADR-0004. module is the Go module path.
func Check(module string, g Graph) []Violation {
	var out []Violation
	froms := make([]string, 0, len(g))
	for from := range g {
		froms = append(froms, from)
	}
	sort.Strings(froms)
	for _, from := range froms {
		for _, to := range g[from] {
			if reason := rule(classify(module, from), classify(module, to)); reason != "" {
				out = append(out, Violation{From: from, To: to, Reason: reason})
			}
		}
	}
	return out
}

type kind int

const (
	external kind = iota // stdlib or third-party
	moduleKind
	platformKind
	configKind
	bootstrapKind
	cmdKind
	otherKind // archtest, testinfra, ...
)

type pkg struct {
	kind   kind
	stdlib bool
	name   string // module name for moduleKind
	layer  string // "" = facade, otherwise domain/app/adapters/...
}

func classify(module, path string) pkg {
	rel, ok := strings.CutPrefix(path, module+"/")
	if !ok {
		first, _, _ := strings.Cut(path, "/")
		return pkg{kind: external, stdlib: !strings.Contains(first, ".")}
	}
	parts := strings.Split(rel, "/")
	switch {
	case len(parts) >= 3 && parts[0] == "internal" && parts[1] == "modules":
		p := pkg{kind: moduleKind, name: parts[2]}
		if len(parts) > 3 {
			p.layer = parts[3]
		}
		return p
	case len(parts) >= 2 && parts[0] == "internal" && parts[1] == "platform":
		return pkg{kind: platformKind}
	case rel == "internal/config":
		return pkg{kind: configKind}
	case rel == "internal/bootstrap":
		return pkg{kind: bootstrapKind}
	case parts[0] == "cmd":
		return pkg{kind: cmdKind}
	}
	return pkg{kind: otherKind}
}

func rule(from, to pkg) string {
	// ADR-0003: outside a module only its facade package is visible.
	if to.kind == moduleKind && to.layer != "" && (from.kind != moduleKind || from.name != to.name) {
		who := "this package"
		if from.kind == moduleKind {
			who = fmt.Sprintf("module %q", from.name)
		}
		return fmt.Sprintf("%s uses internal package of module %q; import its facade internal/modules/%s instead (ADR-0003)",
			who, to.name, to.name)
	}
	// ADR-0004: configuration flows only through bootstrap.
	if to.kind == configKind && from.kind != bootstrapKind && from.kind != cmdKind {
		return "only bootstrap and cmd may import internal/config; pass values in through bootstrap (ADR-0004)"
	}
	if to.kind == bootstrapKind && from.kind != cmdKind {
		return "only cmd may import internal/bootstrap (ADR-0002)"
	}
	if from.kind == platformKind && to.kind == moduleKind {
		return "platform is shared infrastructure and must not depend on modules (ADR-0002)"
	}
	if from.kind != moduleKind {
		return ""
	}
	// ADR-0002: layering inside a module.
	switch from.layer {
	case "domain":
		if !to.stdlib && (to.kind != moduleKind || to.layer != "domain") {
			return fmt.Sprintf("domain layer of module %q may import only the standard library and its own domain (ADR-0002)", from.name)
		}
	case "app":
		if to.kind == moduleKind && to.name == from.name && to.layer == "adapters" {
			return fmt.Sprintf("app layer of module %q must not import its adapters; depend on ports instead (ADR-0002)", from.name)
		}
		if to.kind == platformKind {
			return fmt.Sprintf("app layer of module %q must not import platform; depend on ports instead (ADR-0002)", from.name)
		}
	}
	return ""
}
