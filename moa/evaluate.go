package moa

// This file calculates the objective function and all hard-constraint violations.
// Evaluate returns all details; F and the violation methods are smaller helpers
// used repeatedly by the optimization algorithm.

// Violations stores how much each hard constraint is broken.
// A value of zero means that the corresponding constraint is satisfied.
type Violations struct {
	Skills   float64 // B_j <= L_j <= Bmax_j
	Workload float64 // total hours H <= Hmax
	Limit    float64 // attended sessions <= available sessions
	Rate     float64 // attendance rate for each category and session type >= tau_t
	Slots    float64 // every category/type must be present in every slot >= epsilon
	Prod     float64 // productivity >= ProdMin
	Domain   float64 // every decision variable x >= 0
}

// Total returns the sum of all hard-constraint violations.
func (v Violations) Total() float64 {
	return v.Skills + v.Workload + v.Limit + v.Rate + v.Slots + v.Prod + v.Domain
}

// WithoutSlots returns the total violation except for the slot-presence constraint.
// Initial-solution generation uses this before it distributes sessions over slots.
func (v Violations) WithoutSlots() float64 {
	return v.Total() - v.Slots
}

// Evaluation contains all quantities calculated from one complete solution.
type Evaluation struct {
	Marks   []float64 // estimated mark for each module
	AvgMark float64   // weighted average mark
	Prod    float64   // total productivity
	Pen     float64   // sessions in not-recommended slots
	Hours   float64   // total workload
	Levels  []float64 // achieved level for each skill
	Viol    Violations
	Z       float64 // original objective function
	F       float64 // comparison value: Z + alpha * total violation
}

// Feasible reports whether every hard constraint is satisfied.
// The small tolerance handles floating-point rounding errors.
func (e Evaluation) Feasible() bool {
	return e.Viol.Total() < 1e-9
}

// scratch is temporary storage used during evaluation.
// Fixed-size arrays avoid allocating slices every time MOA evaluates a candidate.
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

// positivePart returns max(0, value), written [value]+ in the mathematical model.
func positivePart(value float64) float64 {
	if value > 0 {
		return value
	}
	return 0
}

// evaluate performs all calculations for a solution and stores them in result.
// It is shared by Evaluate, F and the constraint-checking methods.
func (p *Problem) evaluate(solution Solution, result *scratch) {
	*result = scratch{} // reset every calculated value

	// Aggregated values needed by the formulas.
	var (
		attended [MaxModules][NT]float64  // total sessions for each module and type
		bySlot   [MaxCats][NT][NK]float64 // sessions by category, type and slot
		rates    [MaxCats][NT]float64     // summed attendance rates by category and type
		viol     Violations
	)

	// PASS 1: calculate totals that can be accumulated directly from each Cell.
	for _, cell := range solution {
		x := float64(cell.X)
		module, sessionType, slot := cell.Module, cell.Type, cell.Slot

		if cell.X < 0 {
			viol.Domain -= x
		}

		attended[module][sessionType] += x
		category := p.Category[module]
		bySlot[category][sessionType][slot] += x

		result.hours += p.Hours[module][sessionType] * x
		result.prod += p.Gamma[module][sessionType] * x
		result.pen += p.NotRec[module][sessionType][slot] * x

		for skill := 0; skill < p.P(); skill++ {
			result.levels[skill] += p.A[module][sessionType][skill] * x
		}
	}

	// PASS 2: calculate module marks, attendance rates and session-limit violations.
	weightedMarkTotal := 0.0
	weightTotal := 0.0

	for module := 0; module < p.N(); module++ {
		mark := p.G0[module]

		for sessionType := T(0); sessionType < NT; sessionType++ {
			available := float64(p.Sessions[module][sessionType])
			attendanceRate := attended[module][sessionType] / available

			mark += p.Beta[module][sessionType] * attendanceRate
			category := p.Category[module]
			rates[category][sessionType] += attendanceRate

			viol.Limit += positivePart(attended[module][sessionType] - available)
		}

		if mark > 20 {
			mark = 20
		}
		result.marks[module] = mark

		weightedMarkTotal += p.Rho[module] * mark
		weightTotal += p.Rho[module]
	}

	result.avg = weightedMarkTotal / weightTotal

	// PASS 3: calculate category attendance and time-slot presence violations.
	for category := 0; category < p.G(); category++ {
		for sessionType := T(0); sessionType < NT; sessionType++ {
			minimumRate := p.Tau[sessionType] * p.CatSize[category]
			viol.Rate += positivePart(minimumRate - rates[category][sessionType])

			for slot := K(0); slot < NK; slot++ {
				viol.Slots += positivePart(p.Epsilon - bySlot[category][sessionType][slot])
			}
		}
	}

	// Skill-level bounds, maximum workload and minimum productivity.
	for skill := 0; skill < p.P(); skill++ {
		level := result.levels[skill]
		viol.Skills += positivePart(p.B[skill]-level) + positivePart(level-p.Bmax[skill])
	}

	viol.Workload = positivePart(result.hours - p.Hmax)
	viol.Prod = positivePart(p.ProdMin - result.prod)
	result.viol = viol

	// Original objective: minimize -average mark - mu*productivity + lambda*penalty.
	result.z = -result.avg - p.Mu*result.prod + p.Lambda*result.pen

	// Comparison value adds a penalty for every hard-constraint violation.
	result.f = result.z + p.Alpha*viol.Total()
}

// Evaluate returns all calculated values for a solution.
func (p *Problem) Evaluate(solution Solution) Evaluation {
	var result scratch
	p.evaluate(solution, &result)

	return Evaluation{
		Marks:   append([]float64(nil), result.marks[:p.N()]...),
		AvgMark: result.avg,
		Prod:    result.prod,
		Pen:     result.pen,
		Hours:   result.hours,
		Levels:  append([]float64(nil), result.levels[:p.P()]...),
		Viol:    result.viol,
		Z:       result.z,
		F:       result.f,
	}
}

// F returns the comparison function used to rank two candidate solutions.
func (p *Problem) F(solution Solution) float64 {
	var result scratch
	p.evaluate(solution, &result)
	return result.f
}

// Violations returns the sum of all hard-constraint violations.
func (p *Problem) Violations(solution Solution) float64 {
	var result scratch
	p.evaluate(solution, &result)
	return result.viol.Total()
}

// ViolationsWithoutSlots returns all violations except the slot-presence constraint.
func (p *Problem) ViolationsWithoutSlots(solution Solution) float64 {
	var result scratch
	p.evaluate(solution, &result)
	return result.viol.WithoutSlots()
}

// Feasible reports whether a solution satisfies all hard constraints.
func (p *Problem) Feasible(solution Solution) bool {
	return p.Violations(solution) < 1e-9
}
