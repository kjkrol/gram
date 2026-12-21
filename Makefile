GO = go

# every build, test, bench and run with the simd experiment: aabbworld's pair sweep four boxes
# at a time on a CPU with AVX2; GOEXPERIMENT= on the command line goes without it
GOEXPERIMENT ?= simd
export GOEXPERIMENT

COMMIT_HASH := $(shell git rev-parse --short HEAD)
COMMIT_DATE := $(shell git log -1 --format=%cd --date=format:%Y%m%d)
DIRTY       := $(shell git diff --quiet || echo "-dirty")
RESULT_FILE := bench_results/bench_$(COMMIT_DATE)_$(COMMIT_HASH)$(DIRTY).txt
BENCH_COUNT ?= 5

.PHONY: all demo-start-minimal demo-start-scenes demo-start-split-screen demo-look-animation demo-look-material demo-look-sky demo-look-light demo-look-models demo-look-fields demo-look-ground level-look-ground demo-rules-dialog demo-rules-effect demo-rules-guard demo-rules-mechanisms demo-rules-vision demo-board-atlas demo-board-custom-map demo-board-mine demo-board-roads demo-board-streets level-board-streets demo-board-streets-square demo-board-streets-hex demo-board-buildings demo-board-forest-army demo-navigation-hex demo-navigation-spawn demo-navigation-square demo-motion-bullet demo-motion-collision demo-motion-expanse demo-motion-platformer deps tidy build test bench bench-save clean

all: demo-motion-collision

## demo-<group>-<name>: fetches dependencies and runs examples/<group>/<name>

# start
demo-start-minimal: deps
	$(GO) run ./examples/start/minimal
demo-start-scenes: deps
	$(GO) run ./examples/start/scenes
demo-start-split-screen: deps
	$(GO) run ./examples/start/split-screen

# look
demo-look-animation: deps
	$(GO) run ./examples/look/animation
demo-look-material: deps
	$(GO) run ./examples/look/material
demo-look-sky: deps
	$(GO) run ./examples/look/sky
demo-look-light: deps
	$(GO) run ./examples/look/light
demo-look-models: deps
	$(GO) run ./examples/look/models
demo-look-fields: deps
	$(GO) run ./examples/look/fields
demo-look-ground: deps level-look-ground
	$(GO) run ./examples/look/ground

## level-look-ground: bakes examples/look/ground's level into the user's cache where it does not
## lie baked by these rules: cut into tiles, its board laid, its ground's meshes kept in them
level-look-ground:
	$(GO) run ./examples/look/ground -bake

# rules
demo-rules-dialog: deps
	$(GO) run ./examples/rules/dialog
demo-rules-effect: deps
	$(GO) run ./examples/rules/effect
demo-rules-guard: deps
	$(GO) run ./examples/rules/guard
demo-rules-mechanisms: deps
	$(GO) run ./examples/rules/mechanisms
demo-rules-vision: deps
	$(GO) run ./examples/rules/vision

# board
demo-board-atlas: deps
	$(GO) run ./examples/board/atlas
demo-board-custom-map: deps
	$(GO) run ./examples/board/custom-map
demo-board-mine: deps
	$(GO) run ./examples/board/mine
demo-board-roads: deps
	$(GO) run ./examples/board/roads
demo-board-streets-square: deps
	$(GO) run ./examples/board/streets-square

demo-board-streets-hex: deps
	$(GO) run ./examples/board/streets-hex

demo-board-streets: deps level-board-streets
	$(GO) run ./examples/board/streets

## level-board-streets: bakes examples/board/streets's level into the user's cache where it does
## not lie baked by these rules: its ground's meshes with its roads laid as bands over them, its
## houses of models a cell a room and a porch before a door over the ground
level-board-streets:
	$(GO) run ./examples/board/streets -bake
demo-board-buildings: deps
	$(GO) run ./examples/board/buildings
demo-board-forest-army: deps
	$(GO) run ./examples/board/forest-army

# navigation
demo-navigation-hex: deps
	$(GO) run ./examples/navigation/hex
demo-navigation-spawn: deps
	$(GO) run ./examples/navigation/spawn
demo-navigation-square: deps
	$(GO) run ./examples/navigation/square

# motion
demo-motion-bullet: deps
	$(GO) run ./examples/motion/bullet
demo-motion-collision: deps
	$(GO) run ./examples/motion/collision
demo-motion-expanse: deps
	$(GO) run ./examples/motion/expanse
demo-motion-platformer: deps
	$(GO) run ./examples/motion/platformer

deps:
	$(GO) mod tidy

tidy:
	$(GO) mod tidy

## build: builds every package, the examples too
build:
	$(GO) build ./...

test:
	$(GO) test ./...

## bench: runs the whole suite once, with allocations
bench:
	$(GO) test -bench=. -benchmem -count=1 ./bench/...

## bench-save: runs the suite BENCH_COUNT times and keeps the raw output under bench_results/
bench-save:
	@mkdir -p bench_results
	$(GO) test -bench=. -benchmem -count=$(BENCH_COUNT) ./bench/... > $(RESULT_FILE)
	@echo "Results saved into: $(RESULT_FILE)"

clean:
	$(GO) clean
