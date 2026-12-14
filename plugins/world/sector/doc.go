// Package sector is the world cut into sectors and the levels they are ticked at round the
// observers, the cameras the players look through.
//
// # Levels
//
// A world's Config.Sectors cuts it into square sectors, whole blocks of the space's buckets
// ([Grid]), and its Config.LOD says each one's level (lod.Ladder): every tick the world lays a
// sector at the fullest level any observer sees it at, and marks the entities in it: those at
// L0 carry [L0], those at L1 [L1] and so on, those at L6 [L6]. What lies at L6 is asleep, not
// in the world's space, so no query, sight or collision meets it until its sector comes back.
//
// An observer sees a sector finer at once and coarser only a tenth past a threshold and half a
// sector past its sight (lod.Ladder.Hold), and draws no two sectors side by side more than a
// level apart, lifting the coarser, though one at L6 may lie beside anything. A [Keen] entity
// keeps its sector and the eight round it ticked at its level at most, so those asleep there wake
// before it comes.
//
// # Tiers
//
// Over the sectors the [Grid] has tiers: tier 0 the sectors, a cell of tier k 2ᵏ×2ᵏ of them from
// the grid's corner, the highest one cell over the whole world. A thing standing for good lives
// in a cell ([Grid.Fit]): one no longer than the world's small side by its centre whatever it
// overlaps, a longer one in the lowest tier a cell of which holds it whole; its level is the
// finest of the sectors under that cell ([Grid.Under]).
//
// # Counts
//
// [Counts] counts the changes of something lying in the world by the sectors they touch, so
// whoever keeps what it worked out of a place works it out anew only as that place changes:
// [Counts.Touch] a change under a box, [Counts.Over] and [Counts.Round] a number moving as a
// box's or a sector's sectors change, [Seen] the counts as a reader last took them. The world
// keeps the outlines' (outline.Read.Changes) and the ground's (world.Read.GroundChanges).
//
// # Paces
//
// A system goes at the levels as the plugin owning it says (lod.Paces); world.Plugin.Pace is the
// pace of its Paces, an option of the system's query, by the marks [Far1] to [Far5] of how many
// levels coarser than the finest seen a sector is; world.Plugin.Within keeps a query to one
// scale. At L6 none goes.
//
// # Observers
//
// [Observers] are whoever knows where the players look: the cameras plugin hands the world each
// of its cameras, a minimap's none.
//
// # Vocabulary
//
// Marks: [L0], [L1], [L2], [L3], [L4], [L5], [L6], [Far1], [Far2], [Far3], [Far4], [Far5].
// Components: [Keen].
package sector
