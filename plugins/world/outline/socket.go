package outline

import (
	"fmt"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/uid"
)

// Socket is where a thing standing for good joins another: a place on its edge and how high it
// is there, the way out of it, how wide the opening, its layer, what kind of socket it is and
// whose it is. It is joined to an outline of a kind fitting its own (Register.Fits) lying on
// its layer within Reach before it, half its width where zero, another's than its owner's.
type Socket struct {
	At     geom.Vec
	Way    geom.Vec
	Height float32
	Width  float32
	Reach  float32
	Owner  uid.UID64
	Kind   SocketKind
	Layer  uint8
}

// SocketKind is a kind of socket a plugin named (Register.SocketKind), the zero none.
type SocketKind uint8

// Before appends the ring of the ground before the socket, as wide as it and its Reach long;
// none for a socket leading no way or of no width.
func (s Socket) Before(dst []geom.Vec) []geom.Vec {
	reach := s.Reach
	if reach <= 0 {
		reach = s.Width / 2
	}
	return s.before(dst, reach)
}

// Threshold appends the ring of the ground whoever passes the socket stands on, as wide as it
// and as long, clear of the edge the socket is on; none for a socket leading no way or of no
// width.
func (s Socket) Threshold(dst []geom.Vec) []geom.Vec {
	l := f32.Hypot(s.Way.X, s.Way.Y)
	if l == 0 {
		return dst
	}
	off := thresholdGap * s.Width / l
	s.At = geom.NewVec(s.At.X+s.Way.X*off, s.At.Y+s.Way.Y*off)
	return s.before(dst, s.Width*(1-thresholdGap))
}

// how far out of its socket's edge a threshold begins, a share of its width: the thing the
// socket is on does not bar it
const thresholdGap = 0.05

func (s Socket) before(dst []geom.Vec, reach float32) []geom.Vec {
	l := f32.Hypot(s.Way.X, s.Way.Y)
	if l == 0 || s.Width <= 0 {
		return dst
	}
	out := geom.NewVec(s.Way.X/l*reach, s.Way.Y/l*reach)
	side := geom.NewVec(-s.Way.Y/l*s.Width/2, s.Way.X/l*s.Width/2)
	a, b := s.At.Sub(side), s.At.Add(side)
	return append(dst, a, b, b.Add(out), a.Add(out))
}

// SocketKind names a kind of socket, for the sockets its plugin gives; a name given twice is
// one kind.
func (r *Register) SocketKind(name string) {
	if _, ok := r.sockets[name]; ok {
		return
	}
	if len(r.fits) == 255 {
		panic("outline: more than 255 kinds of sockets")
	}
	r.fits = append(r.fits, map[string]struct{}{})
	r.bars = append(r.bars, map[string]struct{}{})
	r.socketNames = append(r.socketNames, name)
	r.sockets[name] = SocketKind(len(r.fits))
}

// SocketNamed is the kind of socket named name; it panics for one no plugin named.
func (r *Register) SocketNamed(name string) SocketKind {
	k, ok := r.sockets[name]
	if !ok {
		panic(fmt.Sprintf("outline: sockets of the kind %q, which no plugin named", name))
	}
	return k
}

// Fits has sockets of a kind join outlines of a kind, both named before: whoever knows the two
// says it, a game or a plugin given the other.
func (r *Register) Fits(socket, outline string) {
	k := r.SocketNamed(socket)
	if _, ok := r.kinds[outline]; !ok {
		panic(fmt.Sprintf("outline: outlines of the kind %q, which no plugin named", outline))
	}
	r.fits[k-1][outline] = struct{}{}
	r.version++
}

// Bars has outlines of a kind bar sockets of a kind, both named before: one lying on a socket's
// threshold leaves nobody room to pass it.
func (r *Register) Bars(socket, outline string) {
	k := r.SocketNamed(socket)
	if _, ok := r.kinds[outline]; !ok {
		panic(fmt.Sprintf("outline: outlines of the kind %q, which no plugin named", outline))
	}
	r.bars[k-1][outline] = struct{}{}
	r.version++
}

// SocketName is the name a kind of socket was given, empty for none.
func (r *Read) SocketName(k SocketKind) string {
	if k == 0 || int(k) > len(r.r.socketNames) {
		return ""
	}
	return r.r.socketNames[k-1]
}

// Joined calls each for every outline a socket is joined to, till it says false: those of a
// kind fitting its own lying on the ground before it on its layer, another's than its owner's.
func (r *Read) Joined(s Socket, each func(Laid) bool) {
	if s.Kind == 0 || int(s.Kind) > len(r.r.fits) {
		return
	}
	fits := r.r.fits[s.Kind-1]
	r.ring = s.Before(r.ring[:0])
	r.Meeting(Outline{Ring: r.ring, Layer: s.Layer}, func(l Laid) bool {
		if _, ok := fits[l.Kind]; !ok || s.Owner != 0 && l.Owner == s.Owner {
			return true
		}
		return each(l)
	})
}

// Barred calls each for every outline barring a socket, till it says false: those of a kind
// barring its own (Register.Bars) lying on its threshold on its layer, another's than its
// owner's.
func (r *Read) Barred(s Socket, each func(Laid) bool) {
	if s.Kind == 0 || int(s.Kind) > len(r.r.bars) {
		return
	}
	bars := r.r.bars[s.Kind-1]
	if len(bars) == 0 {
		return
	}
	r.ring = s.Threshold(r.ring[:0])
	r.Meeting(Outline{Ring: r.ring, Layer: s.Layer}, func(l Laid) bool {
		if _, ok := bars[l.Kind]; !ok || s.Owner != 0 && l.Owner == s.Owner {
			return true
		}
		return each(l)
	})
}
