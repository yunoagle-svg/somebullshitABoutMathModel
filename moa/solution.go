package moa

// Cell is one decision variable x[m,t,k].
// It stores how many sessions are assigned to one module, session type and slot.
type Cell struct {
	X      int // number of sessions
	Module int // module index
	Type   T   // Course, Worksheet or Practical
	Slot   K   // Morning, Midday or LateAfternoon
}

// Solution is one complete candidate: one Cell for every (module, type, slot).
// Its length is always numberOfModules * NT * NK. Do not append or remove cells.
type Solution []Cell

// idx converts the three indexes (module, type, slot) into one slice position.
func idx(module int, sessionType T, slot K) int {
	return module*NT*NK + int(sessionType)*NK + int(slot)
}

// NewSolution creates a complete solution in which every decision variable is zero.
// The Cell metadata is filled so each position always represents the same variable.
func NewSolution(p *Problem) Solution {
	solution := make(Solution, p.N()*NT*NK)

	for module := 0; module < p.N(); module++ {
		for sessionType := T(0); sessionType < NT; sessionType++ {
			for slot := K(0); slot < NK; slot++ {
				position := idx(module, sessionType, slot)
				solution[position] = Cell{
					Module: module,
					Type:   sessionType,
					Slot:   slot,
				}
			}
		}
	}

	return solution
}

// Get returns x[module, sessionType, slot].
func (s Solution) Get(module int, sessionType T, slot K) int {
	return s[idx(module, sessionType, slot)].X
}

// Set changes x[module, sessionType, slot].
func (s Solution) Set(module int, sessionType T, slot K, value int) {
	s[idx(module, sessionType, slot)].X = value
}

// Attended returns the total number of sessions for one module and session type,
// summed across all time slots.
func (s Solution) Attended(module int, sessionType T) int {
	total := 0
	for slot := K(0); slot < NK; slot++ {
		total += s.Get(module, sessionType, slot)
	}
	return total
}

// Clone makes an independent copy of the solution.
func (s Solution) Clone() Solution {
	copyOfSolution := make(Solution, len(s))
	copy(copyOfSolution, s)
	return copyOfSolution
}
