package moa

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

// MOA = Mother Optimization Algorithm
// Matousova, Trojovsky, Dehghani, Trojovska, Kostra,
// Scientific Reports (2023) 13:10312 (Algorithm 1, Eq. 1 to 10).
//
// A population of candidate solutions (the "children") is improved in 3
// phases at every iteration:
//
//	Phase 1 Education  (exploration):  move towards the best member (the "mother")   Eq. 4, 5
//	Phase 2 Advice     (exploration):  move AWAY from a worse member ("bad behavior") Eq. 6, 7, 8
//	Phase 3 Upbringing (exploitation): small random step, smaller as t grows          Eq. 9, 10
//
// A new position is accepted only if F does not get worse.
//
// Adaptation: MOA works with real numbers, our X are integers with
// 0 <= x <= n. Every new position computed with the formulas of the article
// is ROUNDED, CLAMPED to [0, n] (lb = 0, ub = n_{m,t}) and REPAIRED before
// it is evaluated. Without the repair almost every candidate is infeasible
// and rejected, and nothing improves.

// Config is what the user can set.
type Config struct {
	PopSize    int   // number of initial solutions
	Iterations int   // stopping criterion
	RepairIter int   // effort of the repair function (moves per candidate)
	Seed       int64 // random seed, 0 = pick one from the clock
}

func DefaultConfig() Config {
	return Config{PopSize: 5, Iterations: 50, RepairIter: 1500}
}

func (c Config) validate() error {
	switch {
	case c.PopSize < 2 || c.PopSize > 500:
		return fmt.Errorf("population size must be between 2 and 500 (got %d)", c.PopSize)
	case c.Iterations < 1 || c.Iterations > 100000:
		return fmt.Errorf("iterations must be between 1 and 100000 (got %d)", c.Iterations)
	case c.RepairIter < 0 || c.RepairIter > 1000000:
		return fmt.Errorf("repair effort must be between 0 and 1000000 (got %d)", c.RepairIter)
	}
	return nil
}

// Result is what a run gives back.
type Result struct {
	Problem      *Problem
	Config       Config        // Seed is the seed really used
	Best         Solution      // best solution found
	Eval         Evaluation    // everything about Best
	InitialBestF float64       // best F of the initial population
	History      []float64     // best F after each iteration (convergence figure)
	TimeToBest   time.Duration // when the best solution was found
	TotalTime    time.Duration // duration of the MOA loop (population generation not included)
	Evals        int           // number of evaluations of F
}

// Run generates the initial population and runs MOA.
func Run(p *Problem, cfg Config) (*Result, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Seed == 0 {
		cfg.Seed = time.Now().UnixNano()
	}
	rng := rand.New(rand.NewSource(cfg.Seed))
	pop, err := p.GeneratePopulation(cfg.PopSize, rng)
	if err != nil {
		return nil, err
	}
	return p.MOA(pop, cfg, rng), nil
}

func argMin(F []float64) int { 
	// it return the index smallest value inside a slice of float numbers 
	b := 0
	for i := range F {
		if F[i] < F[b] {
			b = i
		}
	}
	return b
}

// candidateFrom turns a vector of real numbers (one per cell) into a
// solution: round, clamp to [0, n], repair.
func (p *Problem) candidateFrom(v []float64, rng *rand.Rand, repairIter int) Solution {
	c := NewSolution(p)
	for j := range c {
		x := int(math.Round(v[j]))
		if n := p.Sessions[c[j].Module][c[j].Type]; x > n {
			x = n
		}
		if x < 0 {
			x = 0
		}
		c[j].X = x
	}
	p.Repair(c, rng, repairIter)
	return c
}

// MOA runs the algorithm from the given initial population (it is copied, so
// the same population can be given to several algorithms). Only
// cfg.Iterations, cfg.RepairIter and cfg.Seed are used here.
func (p *Problem) MOA(initial []Solution, cfg Config, rng *rand.Rand) *Result {
	start := time.Now()
	N := len(initial)
	pop := make([]Solution, N)
	F := make([]float64, N) // F[i] = F(pop[i])   (Eq. 3)
	evals := 0
	for i := range initial {
		pop[i] = initial[i].Clone()
		F[i] = p.F(pop[i])
		evals++
	}

	m := len(pop[0]) // number of decision variables (one per cell)
	ub := make([]float64, m)
	for j := range ub {
		ub[j] = float64(p.Sessions[pop[0][j].Module][pop[0][j].Type]) // upper bound n_{m,t}
	}
	rand2 := func() float64 { return float64(1 + rng.Intn(2)) } // rand(2) of the article: 1 or 2

	res := &Result{Problem: p, Config: cfg}
	b := argMin(F)
	bestF := F[b]
	best := pop[b].Clone()
	res.InitialBestF = bestF

	v := make([]float64, m) // new position, real numbers

	// try the candidate described by v for member i: accept it if F does not get worse (Eq. 5, 8, 10)
	try := func(i int) {
		c := p.candidateFrom(v, rng, cfg.RepairIter)
		fc := p.F(c)
		evals++
		if fc <= F[i] {
			pop[i], F[i] = c, fc
		}
	}

	for t := 1; t <= cfg.Iterations; t++ {
		// line 6 of Algorithm 1: the mother is the best member
		mother := pop[argMin(F)].Clone()

		for i := 0; i < N; i++ {
			// Phase 1: education.  x_new = x + rand(0,1) * (M - rand(2) * x)
			for j := 0; j < m; j++ {
				x := float64(pop[i][j].X)
				v[j] = x + rng.Float64()*(float64(mother[j].X)-rand2()*x)
			}
			try(i)

			// Phase 2: advice. BB_i = members that are WORSE than i (F_k > F_i);
			// one of them is chosen at random and member i moves away from it.
			// x_new = x + rand(0,1) * (x - rand(2) * SBB)
			var bb []int
			for k := 0; k < N; k++ {
				if F[k] > F[i] {
					bb = append(bb, k)
				}
			}
			if len(bb) > 0 { // the worst member has nobody worse: skip the phase
				sbb := pop[bb[rng.Intn(len(bb))]]
				for j := 0; j < m; j++ {
					x := float64(pop[i][j].X)
					v[j] = x + rng.Float64()*(x-rand2()*float64(sbb[j].X))
				}
				try(i)
			}

			// Phase 3: upbringing.  x_new = x + (1 - 2*rand(0,1)) * (ub - lb) / t
			for j := 0; j < m; j++ {
				v[j] = float64(pop[i][j].X) + (1-2*rng.Float64())*ub[j]/float64(t)
			}
			try(i)
		}

		// line 20: save the best solution so far
		if b := argMin(F); F[b] < bestF {
			bestF = F[b]
			best = pop[b].Clone()
			res.TimeToBest = time.Since(start)
		}
		res.History = append(res.History, bestF)
	}

	res.Best = best
	res.Eval = p.Evaluate(best)
	res.TotalTime = time.Since(start)
	res.Evals = evals
	return res
}
