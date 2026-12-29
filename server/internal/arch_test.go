package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const modulePrefix = "github.com/LCmaster/freelands/server/"

type importRule struct {
	pkg       string
	allowOnly []string // if non-empty, ONLY these internal/ subpaths may be imported
	forbid    []string // forbidden internal/ subpaths (prefix match with segment boundary)
	reason    string
}

func hasInternalPrefix(target, rule string) bool {
	if target == rule {
		return true
	}
	return strings.HasPrefix(target, rule+"/")
}

func TestArchitectureBoundaries(t *testing.T) {
	serverRoot, err := filepath.Abs("..")
	if err != nil {
		t.Fatalf("resolve server root: %v", err)
	}

	rules := []importRule{
		{
			pkg:       "internal/protocol",
			allowOnly: []string{},
			reason:    "protocol must remain a zero-dependency wire DTO package",
		},
		{
			pkg:       "internal/events",
			allowOnly: []string{},
			reason:    "events bus must remain stdlib-only",
		},
		{
			pkg:       "internal/game/ecs",
			allowOnly: []string{},
			reason:    "ecs must remain a pure generic foundation package",
		},
		{
			pkg:       "internal/game/events",
			allowOnly: []string{},
			reason:    "game/events contracts must not import stage, systems, game, network, or protocol",
		},
		{
			pkg:       "internal/network/events",
			allowOnly: []string{"internal/auth", "internal/character"},
			reason:    "network/events carries only transport session lifecycle data",
		},
		{
			pkg:       "internal/game/spatial",
			allowOnly: []string{"internal/game/ecs"},
			reason:    "spatial depends only on ecs among internal packages",
		},
		{
			pkg:    "internal/game/stage",
			forbid: []string{"internal/game/systems", "internal/game/events", "internal/network", "internal/protocol", "internal/config"},
			reason: "stage must not depend on systems, orchestration, transport, protocol, or config",
		},
		{
			pkg:    "internal/game/systems/world",
			forbid: []string{"internal/game/systems/combat", "internal/game/systems/npc", "internal/game/systems/items", "internal/network", "internal/protocol", "internal/config"},
			reason: "systems/world must not import sibling systems, network, protocol, or config",
		},
		{
			pkg:    "internal/game/systems/combat",
			forbid: []string{"internal/game/systems/world", "internal/game/systems/npc", "internal/game/systems/items", "internal/network", "internal/protocol", "internal/config"},
			reason: "systems/combat must not import sibling systems, network, protocol, or config",
		},
		{
			pkg:    "internal/game/systems/items",
			forbid: []string{"internal/game/systems/world", "internal/game/systems/combat", "internal/game/systems/npc", "internal/network", "internal/protocol", "internal/config"},
			reason: "systems/items must not import sibling systems, network, protocol, or config",
		},
		{
			pkg:    "internal/game/systems/npc",
			forbid: []string{"internal/game/systems/combat", "internal/game/systems/items", "internal/network", "internal/protocol", "internal/config"},
			reason: "systems/npc may import systems/world only among sibling systems",
		},
		{
			pkg:    "internal/game",
			forbid: []string{"internal/protocol", "internal/auth", "internal/storage", "internal/config"},
			reason: "game orchestration must stay isolated from network (except network/events), protocol, auth, storage, and config",
		},
		{
			pkg:    "internal/network",
			forbid: []string{"internal/game/stage", "internal/game/systems", "internal/game/ecs", "internal/game/spatial", "internal/storage", "internal/config"},
			reason: "network must communicate with game strictly via game/events",
		},
	}

	leafPkgs := []string{
		"internal/auth",
		"internal/character",
		"internal/item",
		"internal/dialogue",
		"internal/quest",
		"internal/progression",
		"internal/logger",
	}
	for _, lp := range leafPkgs {
		rules = append(rules, importRule{
			pkg:    lp,
			forbid: []string{"internal/game", "internal/network", "internal/protocol", "internal/storage", "internal/config"},
			reason: "domain leaf packages must not depend on game, network, protocol, storage, or config",
		})
	}

	ruleByPkg := make(map[string]importRule, len(rules))
	for _, r := range rules {
		ruleByPkg[r.pkg] = r
	}

	fset := token.NewFileSet()
	err = filepath.WalkDir(serverRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "tmp" || name == "var" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		relDir, err := filepath.Rel(serverRoot, filepath.Dir(path))
		if err != nil {
			return err
		}
		pkgPath := filepath.ToSlash(relDir)
		relFile, _ := filepath.Rel(serverRoot, path)
		relFile = filepath.ToSlash(relFile)

		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}

		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if !strings.HasPrefix(importPath, modulePrefix) {
				continue
			}
			target := strings.TrimPrefix(importPath, modulePrefix)

			// Only cmd/server may import internal/config.
			if hasInternalPrefix(target, "internal/config") && pkgPath != "cmd/server" {
				t.Errorf("%s (%s) imports %s: only cmd/server may import internal/config", relFile, pkgPath, target)
			}

			// internal/network must not import internal/game itself (only internal/game/events).
			if pkgPath == "internal/network" && target == "internal/game" {
				t.Errorf("%s (%s) imports %s: network must communicate with game strictly via game/events", relFile, pkgPath, target)
			}
			// internal/game must not import internal/network itself (only internal/network/events).
			if pkgPath == "internal/game" && target == "internal/network" {
				t.Errorf("%s (%s) imports %s: game must consume transport lifecycle strictly via network/events", relFile, pkgPath, target)
			}

			// Exact package rule check.
			if rule, ok := ruleByPkg[pkgPath]; ok {
				if rule.allowOnly != nil {
					allowed := false
					for _, a := range rule.allowOnly {
						if target == a {
							allowed = true
							break
						}
					}
					if !allowed {
						t.Errorf("%s (%s) imports %s: %s", relFile, pkgPath, target, rule.reason)
					}
				}
				for _, fbd := range rule.forbid {
					if hasInternalPrefix(target, fbd) {
						t.Errorf("%s (%s) imports %s: %s", relFile, pkgPath, target, rule.reason)
					}
				}
			}

			// Prevent any internal/game/* sub-package from importing internal/game root.
			if strings.HasPrefix(pkgPath, "internal/game/") && target == "internal/game" {
				t.Errorf("%s (%s) imports %s: game sub-packages must never import internal/game root", relFile, pkgPath, target)
			}
		}

		// Ensure known internal packages aren't silently importing sibling test-only dirs.
		if slices.Contains([]string{"internal/game/systems"}, pkgPath) {
			t.Errorf("%s: unexpected production file directly in internal/game/systems (use world, combat, npc, or items)", relFile)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk server tree: %v", err)
	}
}
