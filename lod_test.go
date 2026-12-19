package gram_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// unpaced is every system of the plugins walking entities at no pace of the ladder
// (goke.Query.All in place of Paced), with how many such walks it has and why: what it walks is
// no thing in a sector, or it walks only as something changes. A walk as a system is set up
// (Init, or a method taking the *goke.SysInit) is none of them.
var unpaced = map[string]struct {
	walks int
	why   string
}{
	"plugins/atmosphere/climate.weatherSystem": {3,
		"the weather's patches are the sky's cells over the whole world, things of no sector"},
	"plugins/atmosphere/sky.system": {1,
		"the moons are the sky's own, of no place in the world"},
	"plugins/atmosphere/weathering.system": {2,
		"the board's cells weather, and a cell is no entity of the space: no sector marks it"},
	"plugins/board/internal/moments.cellSystem": {1,
		"the cells with rules: a cell is no entity of the space"},
	"plugins/board/internal/terrain.builtSystem": {3,
		"what stands on the cells is a fact of passage, exact at every level: walked as its " +
			"blocks change, an effect turns one of it or a cell is touched, the blocks and " +
			"those under an effect looked at a step"},
	"plugins/board/internal/terrain.entitySystem": {1,
		"the cells' states are facts of passage, exact at every level"},
	"plugins/bridges.storeySystem": {1,
		"by change: as the grid lays a map's storeys anew, the decks standing for them"},
	"plugins/buildings.doors": {2,
		"the floors and the roofs of the houses whose door turned this step, and only then"},
	"plugins/buildings.raiseSystem": {6,
		"the rooms of a house taken down, as it is, and of the sectors gone from the close " +
			"scale, as they go; the houses' entities and their rooms', as a game is loaded"},
	"plugins/cameras.cameraSystem": {1,
		"on a command: the entity a camera is told to follow by its label"},
	"plugins/collision.collisionSystem": {1,
		"hands the space every box where it lies, which the paced sweep reads"},
	"plugins/dialog.talkSystem": {1,
		"as a talk begins: who is talking already, wherever"},
	"plugins/forest.fellSystem": {1,
		"by change: as the outlines' counts move, the trees of the sectors they moved in"},
	"plugins/forest.massSystem": {2,
		"by change: the trees of a forest's stretch as it comes back from the close scale or " +
			"its trees within it change with the outlines; every tree once a game is loaded"},
	"plugins/interiors.insideSystem": {5,
		"the rooms' handles: found anew as the board's passage changes, their lamps read anew " +
			"as their blocks change or an effect turns one, the blocks looked at a step"},
	"plugins/motion.moveSystem": {1,
		"hands the space every box where it lies, which the paced movement left there"},
	"plugins/navigation/internal/routing.System": {2,
		"on an order: the entity a goal names, and the orders' groups once after a load"},
	"plugins/navigation/internal/traffic.System": {2,
		"once as the cells are laid anew or a game loaded: every unit under orders heads anew"},
	"plugins/topography/internal/relief.HeightsSystem": {1,
		"the relief's saved runs, written as its heights change"},
	"plugins/topography/internal/relief.altitudeSystem": {1,
		"what stands is stood on the ground as it comes and as the relief changes"},
	"plugins/underground.storeySystem": {1,
		"by change: as the grid lays a map's storeys anew, the tubes standing for them"},
	"plugins/world.despawnSystem": {1,
		"as a whole is despawned: its pieces go with it"},
	"plugins/world.sectors": {3,
		"the ladder's own: it marks every entity with its sector's level"},
	"plugins/world.sockets": {3,
		"by change: a socket is asked as the outlines and the ground round it change"},
	"plugins/world.wholes": {9,
		"the ladder's own: the aggregates folded and unfolded as their sectors' levels turn"},
}

// Every system goes at a pace of the ladder or says why not (CLAUDE.md, "One ladder of LOD").
func TestSystems_WalkTheirEntitiesAtAPaceOrSayWhyNot(t *testing.T) {
	type system struct{ dir, name string }
	systems := map[system]bool{}
	walks := map[system][]string{}
	fset := token.NewFileSet()
	err := filepath.WalkDir("plugins", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// the map maker's package holds no system
		if d.IsDir() && path == filepath.Join("plugins", "mosaic") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			recv := fn.Recv.List[0].Type
			if star, ok := recv.(*ast.StarExpr); ok {
				recv = star.X
			}
			id, ok := recv.(*ast.Ident)
			if !ok {
				continue
			}
			s := system{filepath.ToSlash(filepath.Dir(path)), id.Name}
			if fn.Name.Name == "Update" && takes(fn, 0, "CmdBuf") {
				systems[s] = true
			}
			if takes(fn, 0, "SysInit") {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if loop, ok := n.(*ast.ForStmt); ok && calls(loop.Init, "All") {
					walks[s] = append(walks[s], fmt.Sprintf("%s:%d",
						path, fset.Position(loop.Pos()).Line))
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for s := range systems {
		names = append(names, s.dir+"."+s.name)
		if len(walks[s]) == 0 {
			continue
		}
		name := s.dir + "." + s.name
		if said, ok := unpaced[name]; !ok {
			t.Errorf("%s walks entities at no pace (%s): give its query a pace "+
				"(world.Plugin.Pace, a Feature's) and walk it Paced, or say why not in unpaced",
				name, strings.Join(walks[s], ", "))
		} else if said.walks != len(walks[s]) {
			t.Errorf("%s has %d walks at no pace (%s), unpaced says %d: pace the new one or "+
				"say why not", name, len(walks[s]), strings.Join(walks[s], ", "), said.walks)
		}
	}
	sort.Strings(names)
	for name := range unpaced {
		if i := sort.SearchStrings(names, name); i == len(names) || names[i] != name {
			t.Errorf("unpaced names %s, no system of the plugins", name)
		} else if dir, typ, _ := strings.Cut(name, "."); len(walks[system{dir, typ}]) == 0 {
			t.Errorf("unpaced names %s, which walks nothing at no pace any more", name)
		}
	}
}

// takes reports whether fn's parameter i is a pointer to a type named name of another package
func takes(fn *ast.FuncDecl, i int, name string) bool {
	if i >= len(fn.Type.Params.List) {
		return false
	}
	star, ok := fn.Type.Params.List[i].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

// calls reports whether stmt is a call of a method named name
func calls(stmt ast.Stmt, name string) bool {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}
