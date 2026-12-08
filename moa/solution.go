package moa

// Cell is one decision variable x_{m,t,k}: the number of sessions of module
// Module, type Type, that the student attends in time slot Slot.
type Cell struct {
	X      int
	Module int // index 0..N-1
	Type   T
	Slot   K
}

// Solution is the decision variable X: one Cell for every (module, type,
// slot), always in the same order, so cell (m,t,k) is at position idx(m,t,k):
//
//	(m=0,t=0,k=0) (m=0,t=0,k=1) (m=0,t=0,k=2) (m=0,t=1,k=0) ... (m=1,t=0,k=0) ...
//
// It always has N*NT*NK cells. Never append to it or remove cells, only change X.
type Solution []Cell

// position of the cell (m,t,k) in the slice
func idx(m int, t T, k K) int {
	return m*NT*NK + int(t)*NK + int(k)
}

// NewSolution returns the empty solution (every x = 0) for this problem.
func NewSolution(p *Problem) Solution {
	s := make(Solution, p.N()*NT*NK)
	for m := 0; m < p.N(); m++ {
		for t := T(0); t < NT; t++ {
			for k := K(0); k < NK; k++ {
				s[idx(m, t, k)] = Cell{Module: m, Type: t, Slot: k}
			}
		}
	}
	return s
}

func (s Solution) Get(m int, t T, k K) int    { return s[idx(m, t, k)].X }
func (s Solution) Set(m int, t T, k K, v int) { s[idx(m, t, k)].X = v }

// Attended is the sum over the 3 slots: sessions attended for (m,t).
func (s Solution) Attended(m int, t T) int {
	total := 0
	for k := K(0); k < NK; k++ {
		total += s.Get(m, t, k)
	}
	return total
}

// Clone returns an independent copy (Cell only holds plain values).
func (s Solution) Clone() Solution {
	c := make(Solution, len(s))
	copy(c, s)
	return c
}
