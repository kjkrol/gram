package world

import (
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/cond"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/uid"
)

// Socket is where an entity standing for good joins what lies before it by its outline, as its
// kind says (outline.Socket; the owner is the entity): its rules are told Joined and Parted.
type Socket struct {
	outline.Socket
}

// whether an entity's socket was joined as its rules were last told
type joint struct {
	Joined bool
}

// Joined is the moment an entity's Socket comes to be joined, once as it does: Kind is its
// socket's, To the kind of the outline lying before it, Other whose that is, zero the map's.
type Joined struct {
	ID    uid.UID64
	Kind  string
	To    string
	Other uid.UID64
}

// Who is the entity joined.
func (j Joined) Who() uid.UID64 { return j.ID }

// JoinedTo is the word of an entity joined to an outline of a kind.
func JoinedTo(kind string) cond.Word[Joined] {
	return cond.NewWord("joined to "+kind, func(j Joined) bool { return j.To == kind })
}

// Parted is the moment an entity's Socket is joined no more, once as what lay before it goes.
type Parted struct {
	ID   uid.UID64
	Kind string
}

// Who is the entity parted.
func (p Parted) Who() uid.UID64 { return p.ID }

var (
	_ host.About = Joined{}
	_ host.About = Parted{}
)

// tells the entities with a Socket their Joined and Parted, asking the outlines anew as they
// change
type sockets struct {
	w *module

	joined host.Rules[Joined]
	parted host.Rules[Parted]

	fresh   *goke.Query
	all     *goke.Query
	cols    *cgoke.Columns
	socket  goke.Comp[Socket]
	joint   goke.Comp[joint]
	jointID goke.CompID

	// one more than the outlines' count the sockets were last asked at, 0 never; again asks
	// them all at the next step whatever it is
	at    uint64
	again bool
	// a chunk's: what lies before each socket and whether its joint turned
	ids          []uid.UID64
	now          []outline.Laid
	came, went   []bool
	cameAt       func(i int) bool
	wentAt       func(i int) bool
	joinedOf     func(i int) Joined
	partedOf     func(i int) Parted
	found        outline.Laid
	finds        bool
	first        func(outline.Laid) bool
	socketsOfRow []Socket
	// while they are shown, every socket as the last step left it
	marks []socketMark
	ring  []geom.Vec
}

func newSockets(w *module) *sockets {
	s := &sockets{w: w}
	s.cameAt = func(i int) bool { return s.came[i] }
	s.wentAt = func(i int) bool { return s.went[i] }
	s.joinedOf = func(i int) Joined {
		return Joined{
			ID:    s.ids[i],
			Kind:  s.w.p.read.outlines.SocketName(s.socketsOfRow[i].Kind),
			To:    s.now[i].Kind,
			Other: s.now[i].Owner,
		}
	}
	s.partedOf = func(i int) Parted {
		return Parted{
			ID:   s.ids[i],
			Kind: s.w.p.read.outlines.SocketName(s.socketsOfRow[i].Kind),
		}
	}
	s.first = func(l outline.Laid) bool {
		s.found, s.finds = l, true
		return false
	}
	return s
}

func (s *sockets) Init(si *goke.SysInit) {
	si.RegComp[Socket]()
	s.jointID = si.RegComp[joint]()
	s.fresh = si.NewQueryBuilder().
		Include(goke.Include[Socket]()).Exclude(goke.Exclude[joint]()).Build()
	qb := si.NewQueryBuilder(&s.socket, &s.joint)
	s.cols = cgoke.NewColumns(qb)
	s.joined.Bind(s.cols)
	s.parted.Bind(s.cols)
	s.all = qb.Build()
}

func (s *sockets) Update(cb *goke.CmdBuf, d time.Duration) {
	read := s.w.p.read.outlines
	version := read.ChangedAnywhere() + 1
	ask := s.again || s.at != version
	s.again = false
	for s.fresh.All(); s.fresh.Next(); {
		for _, id := range s.fresh.Cursor().IDs {
			cb.AddOne(id, s.jointID, joint{})
			s.again = true
		}
	}
	s.mark()
	if !ask {
		return
	}
	s.at = version
	t := s.w.tick(d)
	for s.all.All(); s.all.Next(); {
		cur := s.all.Cursor()
		socks, joints := s.socket.Slice(cur), s.joint.Slice(cur)
		s.ids, s.socketsOfRow = cur.IDs, socks
		s.now, s.came, s.went = s.now[:0], s.came[:0], s.went[:0]
		turned := false
		for i, id := range cur.IDs {
			sock := socks[i].Socket
			sock.Owner = id
			s.found, s.finds = outline.Laid{}, false
			read.Joined(sock, s.first)
			s.now = append(s.now, s.found)
			s.came = append(s.came, s.finds && !joints[i].Joined)
			s.went = append(s.went, !s.finds && joints[i].Joined)
			turned = turned || s.finds != joints[i].Joined
			joints[i].Joined = s.finds
		}
		if !turned {
			continue
		}
		s.parted.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.wentAt, s.partedOf)
		s.joined.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.cameAt, s.joinedOf)
	}
}

// mark notes every socket for the view while the setting has them shown: as the step began,
// a joint turning this step shown from the next
func (s *sockets) mark() {
	s.marks = s.marks[:0]
	if !s.w.p.Res.Settings.Sockets {
		return
	}
	for s.all.All(); s.all.Next(); {
		cur := s.all.Cursor()
		joints := s.joint.Slice(cur)
		for i, sock := range s.socket.Slice(cur) {
			s.ring = sock.Before(s.ring[:0])
			if len(s.ring) != 4 {
				continue
			}
			s.marks = append(s.marks, socketMark{
				ring:   [4]geom.Vec(s.ring),
				height: sock.Height,
				joined: joints[i].Joined,
			})
		}
	}
}
