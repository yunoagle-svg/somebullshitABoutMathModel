package moa

// Objective function and constraints of the subject (sections 4 to 7 of
// "Objective_and_Constraints_Formulas.pdf"), computed in ONE pass over the
// cells. Evaluate gives every intermediate quantity (for display and export);
// F, Violations and Feasible are the light versions the algorithms call
// thousands of times.

// Violations is, for every hard constraint, how much it is broken
// ([u]+ = max(0,u) in the PDF). 0 means the constraint is respected.
type Violations struct {
	Skills   float64 // constraint 1: B_j <= L_j <= Bmax_j
	Workload float64 // constraint 2: H <= Hmax
	Limit    float64 // constraint 3: sum_k x <= n
	Rate     float64 // constraint 4 (first part): attendance rate per category and type >= tau_t
	Slots    float64 // constraint 4 (second part): every category present in every slot (>= epsilon)
	Prod     float64 // constraint 5: Prod >= Prodmin
	Domain   float64 // x >= 0
}

// Total is constraintViolations(X).
func (v Violations) Total() float64 {
	return v.Skills + v.Workload + v.Limit + v.Rate + v.Slots + v.Prod + v.Domain
}

// WithoutSlots is the part of the violations that does not depend on the
// slots (used to build random solutions in two steps, see random.go).
func (v Violations) WithoutSlots() float64 { return v.Total() - v.Slots }

// Evaluation is everything computed from one solution.
type Evaluation struct {
	Marks   []float64 // estimated mark of each module (out of 20)
	AvgMark float64   // weighted average mark
	Prod    float64   // overall productivity
	Pen     float64   // sessions attended in not-recommended slots
	Hours   float64   // total workload H
	Levels  []float64 // level reached for each skill, L_j
	Viol    Violations
	Z       float64 // objective function (to minimize)
	F       float64 // comparison function F = Z + alpha * violations
}

// Feasible is true when no hard constraint is broken (small tolerance
// because floating point numbers are added).
func (e Evaluation) Feasible() bool { return e.Viol.Total() < 1e-9 }

// scratch holds the same numbers in fixed-size arrays so that evaluating a
// solution does not allocate memory.
type scratch struct {
	marks  [MaxModules]float64
	levels [MaxSkills]float64
	avg    float64
	prod   float64
	pen    float64
	hours  float64
	viol   Violations
	z, f   float64
}

func pos(u float64) float64 { // [u]+
	if u > 0 {
		return u
	}
	return 0
}

func (p *Problem) evaluate(s Solution, c *scratch) {
	*c = scratch{}
	var (
		tot  [MaxModules][NT]float64  // sum_k x_{m,t,k}
		slot [MaxCats][NT][NK]float64 // sum_m cat(m,g) x_{m,t,k}
		rate [MaxCats][NT]float64     // sum_m cat(m,g) r_{m,t}
		v    Violations
	)
	P := p.P()

	// one pass over the cells: H, Prod, Pen, L_j and the sums above
	for _, cell := range s {
		x := float64(cell.X)
		m, t, k := cell.Module, cell.Type, cell.Slot
		if cell.X < 0 {
			v.Domain -= x
		}
		tot[m][t] += x
		slot[p.Category[m]][t][k] += x
		c.hours += p.Hours[m][t] * x
		c.prod += p.Gamma[m][t] * x
		c.pen += p.NotRec[m][t][k] * x
		for j := 0; j < P; j++ {
			c.levels[j] += p.A[m][t][j] * x
		}
	}

	// marks, attendance rates, constraint 3
	num, den := 0.0, 0.0
	for m := 0; m < p.N(); m++ {
		mark := p.G0[m]
		for t := 0; t < NT; t++ {
			n := float64(p.Sessions[m][t])
			r := tot[m][t] / n // r_{m,t}
			mark += p.Beta[m][t] * r
			rate[p.Category[m]][t] += r
			v.Limit += pos(tot[m][t] - n)
		}
		if mark > 20 {
			mark = 20
		}
		c.marks[m] = mark // G^_m = min(20, G0 + sum_t beta * r)
		num += p.Rho[m] * mark
		den += p.Rho[m]
	}
	c.avg = num / den // G_bar

	// constraint 4: rate per category and type, and presence in every slot
	for g := 0; g < p.G(); g++ {
		for t := 0; t < NT; t++ {
			v.Rate += pos(p.Tau[t]*p.CatSize[g] - rate[g][t])
			for k := 0; k < NK; k++ {
				v.Slots += pos(p.Epsilon - slot[g][t][k])
			}
		}
	}
	for j := 0; j < P; j++ { // constraint 1
		v.Skills += pos(p.B[j]-c.levels[j]) + pos(c.levels[j]-p.Bmax[j])
	}
	v.Workload = pos(c.hours - p.Hmax) // constraint 2
	v.Prod = pos(p.ProdMin - c.prod)   // constraint 5

	c.viol = v
	c.z = -c.avg - p.Mu*c.prod + p.Lambda*c.pen // Z = -G_bar - mu*Prod + lambda*Pen
	c.f = c.z + p.Alpha*v.Total()               // F = Z + alpha * violations
}

// Evaluate computes everything about s.
func (p *Problem) Evaluate(s Solution) Evaluation {
	var c scratch
	p.evaluate(s, &c)
	return Evaluation{
		Marks:   append([]float64(nil), c.marks[:p.N()]...),
		AvgMark: c.avg,
		Prod:    c.prod,
		Pen:     c.pen,
		Hours:   c.hours,
		Levels:  append([]float64(nil), c.levels[:p.P()]...),
		Viol:    c.viol,
		Z:       c.z,
		F:       c.f,
	}
}

// F is the comparison function F(X) = Z(X) + alpha * constraintViolations(X).
func (p *Problem) F(s Solution) float64 {
	var c scratch
	p.evaluate(s, &c)
	return c.f
}

// Violations is constraintViolations(X).
func (p *Problem) Violations(s Solution) float64 {
	var c scratch
	p.evaluate(s, &c)
	return c.viol.Total()
}

// ViolationsWithoutSlots is constraintViolations(X) without constraint 4b.
func (p *Problem) ViolationsWithoutSlots(s Solution) float64 {
	var c scratch
	p.evaluate(s, &c)
	return c.viol.WithoutSlots()
}

// Feasible is true when s respects every hard constraint.
func (p *Problem) Feasible(s Solution) bool {
	return p.Violations(s) < 1e-9
}
