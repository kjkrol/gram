package outline_test

import (
	"testing"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/plugins/world/outline"
)

// door is a socket of the kind door, 2 wide, at a place and facing a way
func door(r *outline.Register, x, y, wx, wy float32) outline.Socket {
	return outline.Socket{
		At:    geom.NewVec(x, y),
		Way:   geom.NewVec(wx, wy),
		Width: 2,
		Kind:  r.SocketNamed("door"),
	}
}

func joined(r *outline.Read, s outline.Socket) []string {
	var kinds []string
	r.Joined(s, func(l outline.Laid) bool {
		kinds = append(kinds, r.Name(l.Kind))
		return true
	})
	return kinds
}

func TestRegister_ASocketIsJoinedToWhatFitsItLyingBeforeItOnItsLayer(t *testing.T) {
	for _, sectors := range []bool{false, true} {
		r, _ := register(sectors)
		r.SocketKind("door")
		r.SocketKind("gate")
		r.Fits("door", "road")
		read := r.Read()
		lot := r.Lay(street(r))
		r.Lay(outline.Outline{Kind: r.Named("house"), Ring: box(600, 506, 640, 530)})
		facing := door(r, 300, 493.5, 0, 1)
		if got := joined(read, facing); len(got) != 1 || got[0] != "road" {
			t.Errorf("sectors %v: a door onto the road is joined to %v", sectors, got)
		}
		upstairs := facing
		upstairs.Layer = deck
		gate := facing
		gate.Kind = r.SocketNamed("gate")
		for name, s := range map[string]outline.Socket{
			"a door facing away from the road":      door(r, 300, 493.5, 0, -1),
			"a door of another layer":               upstairs,
			"a door onto a house, which fits none":  door(r, 620, 531.5, 0, -1),
			"a gate, which fits no road":            gate,
			"a socket of no kind":                   {At: facing.At, Way: facing.Way, Width: 2},
			"a socket of a kind the register lacks": {At: facing.At, Way: facing.Way, Kind: 9},
		} {
			if got := joined(read, s); len(got) != 0 {
				t.Errorf("sectors %v: %s is joined to %v", sectors, name, got)
			}
		}
		far := door(r, 300, 491, 0, 1)
		if got := joined(read, far); len(got) != 0 {
			t.Errorf("sectors %v: a door 3 off the road reaching 1 is joined to %v", sectors, got)
		}
		far.Reach = 4
		if got := joined(read, far); len(got) != 1 {
			t.Errorf("sectors %v: a door 3 off the road reaching 4 is joined to %v", sectors, got)
		}
		r.Lift(lot)
		if got := joined(read, facing); len(got) != 0 {
			t.Errorf("sectors %v: the road gone, its door is joined to %v", sectors, got)
		}
	}
}

func TestRegister_ASocketIsNotJoinedToItsOwnersOutline(t *testing.T) {
	r, _ := register(true)
	r.SocketKind("door")
	r.Fits("door", "road")
	own := street(r)
	own.Owner = 7
	r.Lay(own)
	mine := door(r, 300, 493.5, 0, 1)
	mine.Owner = 7
	theirs := mine
	theirs.Owner = 8
	read := r.Read()
	if got := joined(read, mine); len(got) != 0 {
		t.Errorf("a socket is joined to its owner's own outline: %v", got)
	}
	if got := joined(read, theirs); len(got) != 1 {
		t.Errorf("another's socket is joined to %v, want the road", got)
	}
}

func TestRegister_WhatFitsIsAChangeAndAKindUnnamedIsRefused(t *testing.T) {
	r, _ := register(true)
	r.SocketKind("door")
	r.SocketKind("door")
	read := r.Read()
	if name := read.SocketName(r.SocketNamed("door")); name != "door" {
		t.Errorf("the kind door is named %q", name)
	}
	before := read.ChangedAnywhere()
	r.Fits("door", "road")
	if read.ChangedAnywhere() == before {
		t.Error("a kind of socket fitting a kind of outline changed nothing")
	}
	for name, refused := range map[string]func(){
		"a socket kind unnamed":   func() { r.SocketNamed("gate") },
		"an outline kind unnamed": func() { r.Fits("door", "wood") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s was taken", name)
				}
			}()
			refused()
		}()
	}
}

func TestRegister_ASocketIsBarredByWhatBarsItLyingOnItsThreshold(t *testing.T) {
	r, _ := register(true)
	r.SocketKind("door")
	r.Fits("door", "road")
	r.Bars("door", "house")
	read := r.Read()
	r.Lay(street(r))
	r.Lay(outline.Outline{Kind: r.Named("house"), Ring: box(600, 506, 640, 530), Owner: 7})
	barred := func(s outline.Socket) []string {
		var kinds []string
		read.Barred(s, func(l outline.Laid) bool {
			kinds = append(kinds, read.Name(l.Kind))
			return true
		})
		return kinds
	}
	if got := barred(door(r, 620, 531.5, 0, -1)); len(got) != 1 || got[0] != "house" {
		t.Errorf("a door 1.5 off a house, 2 wide, is barred by %v, want the house", got)
	}
	own := door(r, 620, 531.5, 0, -1)
	own.Owner = 7
	for name, s := range map[string]outline.Socket{
		"a door 3 off the house":            door(r, 620, 533, 0, -1),
		"a door onto the road, which fits":  door(r, 300, 493.5, 0, 1),
		"the house's own door":              own,
		"a door facing away from the house": door(r, 620, 531.5, 0, 1),
	} {
		if got := barred(s); len(got) != 0 {
			t.Errorf("%s is barred by %v", name, got)
		}
	}
}
