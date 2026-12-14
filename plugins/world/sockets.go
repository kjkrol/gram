package world

import (
	"time"

	"github.com/kjkrol/aabbworld/geom"
	"github.com/kjkrol/ceremony/cond"
	cgoke "github.com/kjkrol/ceremony/goke"
	"github.com/kjkrol/ceremony/host"
	"github.com/kjkrol/goke/v3"
	"github.com/kjkrol/gram/internal/f32"
	"github.com/kjkrol/gram/plugins/world/outline"
	"github.com/kjkrol/uid"
)

// Socket is where an entity standing for good joins what lies before it by its outline, as its
// kind says (outline.Socket; the owner is the entity): its rules are told Joined and Parted,
// Barred and Cleared. Step is how far over or under its Height the ground on its threshold may
// lie without barring it, zero any.
type Socket struct {
	outline.Socket
	Step float32
}

// Joint is how an entity's Socket stood as its rules were last told: joined to what fits it,
// barred by what lies on its threshold or by the ground there, and one more than the count of
// the changes round it, the outlines' (outline.Read.ChangedOver) and the ground's, it was asked
// at. The world's to write.
type Joint struct {
	Joined bool
	Barred bool
	Asked  uint64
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

// Barred is the moment an entity's Socket comes to be barred, once as it does: By is the kind
// of the outline lying on its threshold and Other whose that is, none where the ground there
// lies too far over or under it.
type Barred struct {
	ID    uid.UID64
	Kind  string
	By    string
	Other uid.UID64
}

// Who is the entity barred.
func (b Barred) Who() uid.UID64 { return b.ID }

// Cleared is the moment an entity's Socket is barred no more, once as what barred it goes.
type Cleared struct {
	ID   uid.UID64
	Kind string
}

// Who is the entity cleared.
func (c Cleared) Who() uid.UID64 { return c.ID }

var (
	_ host.About = Joined{}
	_ host.About = Parted{}
	_ host.About = Barred{}
	_ host.About = Cleared{}
)

// tells the entities with a Socket their Joined and Parted, asking the outlines anew as they
// change
type sockets struct {
	w *module

	joined  host.Rules[Joined]
	parted  host.Rules[Parted]
	barred  host.Rules[Barred]
	cleared host.Rules[Cleared]

	fresh   *goke.Query
	all     *goke.Query
	cols    *cgoke.Columns
	socket  goke.Comp[Socket]
	joint   goke.Comp[Joint]
	jointID goke.CompID

	// one more than the outlines' count the sockets were last asked at, 0 never; again asks
	// them all at the next step whatever it is
	at    uint64
	again bool
	// how many sockets were asked about, ever
	asked uint64
	// a chunk's: what lies before each socket and whether its joint turned
	ids          []uid.UID64
	now          []outline.Laid
	came, went   []bool
	cameAt       func(i int) bool
	wentAt       func(i int) bool
	joinedOf     func(i int) Joined
	partedOf     func(i int) Parted
	bars         []outline.Laid
	shut, freed  []bool
	shutAt       func(i int) bool
	freedAt      func(i int) bool
	barredOf     func(i int) Barred
	clearedOf    func(i int) Cleared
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
			To:    s.w.p.read.outlines.Name(s.now[i].Kind),
			Other: s.now[i].Owner,
		}
	}
	s.partedOf = func(i int) Parted {
		return Parted{
			ID:   s.ids[i],
			Kind: s.w.p.read.outlines.SocketName(s.socketsOfRow[i].Kind),
		}
	}
	s.shutAt = func(i int) bool { return s.shut[i] }
	s.freedAt = func(i int) bool { return s.freed[i] }
	s.barredOf = func(i int) Barred {
		return Barred{
			ID:    s.ids[i],
			Kind:  s.w.p.read.outlines.SocketName(s.socketsOfRow[i].Kind),
			By:    s.w.p.read.outlines.Name(s.bars[i].Kind),
			Other: s.bars[i].Owner,
		}
	}
	s.clearedOf = func(i int) Cleared {
		return Cleared{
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
	s.jointID = si.RegComp[Joint]()
	s.fresh = si.NewQueryBuilder().
		Include(goke.Include[Socket]()).Exclude(goke.Exclude[Joint]()).Build()
	qb := si.NewQueryBuilder(&s.socket, &s.joint)
	s.cols = cgoke.NewColumns(qb)
	s.joined.Bind(s.cols)
	s.parted.Bind(s.cols)
	s.barred.Bind(s.cols)
	s.cleared.Bind(s.cols)
	s.all = qb.Build()
}

func (s *sockets) Update(cb *goke.CmdBuf, d time.Duration) {
	read := s.w.p.read.outlines
	grounds := s.w.grounds
	version := read.ChangedAnywhere() + grounds.Any() + 1
	ask := s.again || s.at != version
	s.again = false
	for s.fresh.All(); s.fresh.Next(); {
		for _, id := range s.fresh.Cursor().IDs {
			cb.AddOne(id, s.jointID, Joint{})
			s.again = true
		}
	}
	s.mark()
	if !ask {
		return
	}
	// a game loaded counts its outlines anew: every socket asked once
	every := s.at == 0
	s.at = version
	t := s.w.tick(d)
	for s.all.All(); s.all.Next(); {
		cur := s.all.Cursor()
		socks, joints := s.socket.Slice(cur), s.joint.Slice(cur)
		s.ids, s.socketsOfRow = cur.IDs, socks
		s.now, s.came, s.went = s.now[:0], s.came[:0], s.went[:0]
		s.bars, s.shut, s.freed = s.bars[:0], s.shut[:0], s.freed[:0]
		turned, barred := false, false
		for i, id := range cur.IDs {
			sock := socks[i].Socket
			box := sock.Box()
			asked := read.ChangedOver(box) + 1
			if socks[i].Step > 0 {
				asked += grounds.Over(box)
			}
			if joints[i].Asked == asked && !every {
				s.skip()
				continue
			}
			joints[i].Asked = asked
			s.asked++
			sock.Owner = id
			s.found, s.finds = outline.Laid{}, false
			read.Joined(sock, s.first)
			s.now = append(s.now, s.found)
			s.came = append(s.came, s.finds && !joints[i].Joined)
			s.went = append(s.went, !s.finds && joints[i].Joined)
			turned = turned || s.finds != joints[i].Joined
			joints[i].Joined = s.finds
			s.found, s.finds = outline.Laid{}, false
			read.Barred(sock, s.first)
			s.finds = s.finds || s.stepped(socks[i])
			s.bars = append(s.bars, s.found)
			s.shut = append(s.shut, s.finds && !joints[i].Barred)
			s.freed = append(s.freed, !s.finds && joints[i].Barred)
			barred = barred || s.finds != joints[i].Barred
			joints[i].Barred = s.finds
		}
		if turned {
			s.parted.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.wentAt, s.partedOf)
			s.joined.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.cameAt, s.joinedOf)
		}
		if barred {
			s.cleared.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.freedAt, s.clearedOf)
			s.barred.RunWhere(t, s.cols.Row(cur), len(cur.IDs), s.shutAt, s.barredOf)
		}
	}
}

// skip leaves a socket of the chunk as it stood, nothing round it changed
func (s *sockets) skip() {
	s.now = append(s.now, outline.Laid{})
	s.came, s.went = append(s.came, false), append(s.went, false)
	s.bars = append(s.bars, outline.Laid{})
	s.shut, s.freed = append(s.shut, false), append(s.freed, false)
}

// stepped reports whether the ground at the far end of sock's threshold lies further over or
// under it than its Step
func (s *sockets) stepped(sock Socket) bool {
	l := f32.Hypot(sock.Way.X, sock.Way.Y)
	if sock.Step <= 0 || l == 0 || s.w.ground == nil {
		return false
	}
	out := geom.NewVec(sock.At.X+sock.Way.X/l*sock.Width, sock.At.Y+sock.Way.Y/l*sock.Width)
	return f32.Abs(s.w.groundAt(out)-sock.Height) > sock.Step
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
			m := socketMark{
				ring:   [4]geom.Vec(s.ring),
				joined: joints[i].Joined,
				barred: joints[i].Barred,
			}
			for k, at := range m.ring {
				m.heights[k] = max(s.w.groundAt(at), sock.Height)
			}
			s.marks = append(s.marks, m)
		}
	}
}
