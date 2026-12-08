package moa

import "math/rand"

// Repair (step 7) brings s back towards the feasible region, in place.
//
// Up to maxIter times: add or remove 1 session in a random cell and keep the
// change only if the total violation does not get worse; stop as soon as it
// is 0. The moves always stay inside 0 <= x <= n.
// It returns true if s is feasible at the end.
func (p *Problem) Repair(s Solution, rng *rand.Rand, maxIter int) bool {
	cur := p.Violations(s)
	for it := 0; it < maxIter && cur > 1e-9; it++ {
		c := rng.Intn(len(s)) // random cell (m,t,k)
		step := 1
		if rng.Intn(2) == 0 {
			step = -1
		}
		old := s[c].X
		if old+step < 0 || old+step > p.Sessions[s[c].Module][s[c].Type] {
			continue
		}
		s[c].X = old + step
		if v := p.Violations(s); v <= cur {
			cur = v // not worse: keep
		} else {
			s[c].X = old // worse: undo
		}
	}
	return cur < 1e-9
}
