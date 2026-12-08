package moa

import (
	"fmt"
	"math"
	"math/rand"
	"time"
)

// MOA is the Mother Optimization Algorithm.
// It improves a population through three phases in every iteration:
//  1. Education: move towards the best population member (the mother).
//  2. Advice: move away from a randomly selected worse member.
//  3. Upbringing: make a random step that becomes smaller over time.
//
// Every generated position is rounded, restricted to its variable bounds,
// repaired, and accepted only when its comparison value does not get worse.

// Config contains the settings that control one MOA run.
type Config struct {
	PopSize    int   // number of candidate solutions
	Iterations int   // number of MOA iterations
	RepairIter int   // repair attempts for each generated candidate
	Seed       int64 // random seed; zero means choose a seed from the clock
}

// DefaultConfig returns the standard settings used by the project.
func DefaultConfig() Config {
	return Config{
		PopSize:    5,
		Iterations: 50,
		RepairIter: 1500,
	}
}

// validate checks that the configuration is inside the supported limits.
func (c Config) validate() error {
	switch {
	case c.PopSize < 2 || c.PopSize > 500:
		return fmt.Errorf("population size must be between 2 and 500 (got %d)", c.PopSize)
	case c.Iterations < 1 || c.Iterations > 100000:
		return fmt.Errorf("iterations must be between 1 and 100000 (got %d)", c.Iterations)
	case c.RepairIter < 0 || c.RepairIter > 1000000:
		return fmt.Errorf("repair effort must be between 0 and 1000000 (got %d)", c.RepairIter)
	default:
		return nil
	}
}

// Result contains the best solution and statistics from one completed run.
type Result struct {
	Problem      *Problem
	Config       Config
	Best         Solution
	Eval         Evaluation
	InitialBestF float64
	History      []float64
	TimeToBest   time.Duration
	TotalTime    time.Duration
	Evals        int
}

// Run validates the settings, creates the random generator and initial
// population, then starts MOA.
func Run(p *Problem, config Config) (*Result, error) {
	if err := config.validate(); err != nil {
		return nil, err
	}

	if config.Seed == 0 {
		config.Seed = time.Now().UnixNano()
	}

	rng := rand.New(rand.NewSource(config.Seed))
	initialPopulation, err := p.GeneratePopulation(config.PopSize, rng)
	if err != nil {
		return nil, err
	}

	return p.MOA(initialPopulation, config, rng), nil
}

// argMin returns the index of the smallest value in values.
// The caller must provide a non-empty slice.
func argMin(values []float64) int {
	bestIndex := 0
	for i := 1; i < len(values); i++ {
		if values[i] < values[bestIndex] {
			bestIndex = i
		}
	}
	return bestIndex
}

// candidateFrom converts the real-valued MOA position into a validly bounded
// integer solution, then asks Repair to reduce any remaining constraint violations.
func (p *Problem) candidateFrom(position []float64, rng *rand.Rand, repairAttempts int) Solution {
	candidate := NewSolution(p)

	for i := range candidate {
		value := int(math.Round(position[i]))
		cell := candidate[i]
		maximum := p.Sessions[cell.Module][cell.Type]

		// Keep the integer decision variable inside its individual bounds.
		if value > maximum {
			value = maximum
		}
		if value < 0 {
			value = 0
		}

		candidate[i].X = value
	}

	p.Repair(candidate, rng, repairAttempts)
	return candidate
}

// MOA runs the optimization algorithm using the supplied initial population.
// The initial solutions are cloned, so this method does not modify the caller's slice.
func (p *Problem) MOA(initial []Solution, config Config, rng *rand.Rand) *Result {
	startTime := time.Now()
	populationSize := len(initial)

	// The algorithm keeps solutions and their comparison values in matching positions:
	// population[i] is evaluated by fitness[i].
	population := make([]Solution, populationSize)
	fitness := make([]float64, populationSize)
	evaluationCount := 0

	for i := range initial {
		population[i] = initial[i].Clone()
		fitness[i] = p.F(population[i])
		evaluationCount++
	}

	// There is one MOA coordinate for every Cell in a Solution.
	variableCount := len(population[0])
	upperBounds := make([]float64, variableCount)
	for variable := 0; variable < variableCount; variable++ {
		cell := population[0][variable]
		upperBounds[variable] = float64(p.Sessions[cell.Module][cell.Type])
	}

	// rand2 is the article's rand(2): it returns either 1 or 2.
	rand2 := func() float64 {
		return float64(1 + rng.Intn(2))
	}

	result := &Result{
		Problem: p,
		Config:  config,
	}

	bestIndex := argMin(fitness)
	bestFitness := fitness[bestIndex]
	bestSolution := population[bestIndex].Clone()
	result.InitialBestF = bestFitness

	// position temporarily stores the real-valued coordinates produced by a phase.
	position := make([]float64, variableCount)

	// evaluateAndMaybeAccept converts position into a candidate and replaces
	// population[i] only if the candidate's comparison value is no worse.
	evaluateAndMaybeAccept := func(i int) {
		candidate := p.candidateFrom(position, rng, config.RepairIter)
		candidateFitness := p.F(candidate)
		evaluationCount++

		if candidateFitness <= fitness[i] {
			population[i] = candidate
			fitness[i] = candidateFitness
		}
	}

	// Main MOA loop.
	for iteration := 1; iteration <= config.Iterations; iteration++ {
		// The best current population member is the mother for this iteration.
		motherIndex := argMin(fitness)
		mother := population[motherIndex].Clone()

		// Improve each population member in turn.
		for member := 0; member < populationSize; member++ {

			// PHASE 1 — EDUCATION
			// Move the member towards the mother using the article's equation.
			for variable := 0; variable < variableCount; variable++ {
				current := float64(population[member][variable].X)
				motherValue := float64(mother[variable].X)
				position[variable] = current + rng.Float64()*(motherValue-rand2()*current)
			}
			evaluateAndMaybeAccept(member)

			// PHASE 2 — ADVICE
			// Collect members whose current fitness is worse than this member's fitness.
			var worseMembers []int
			for other := 0; other < populationSize; other++ {
				if fitness[other] > fitness[member] {
					worseMembers = append(worseMembers, other)
				}
			}

			// The worst member has no member worse than itself, so this phase is skipped.
			if len(worseMembers) > 0 {
				selected := worseMembers[rng.Intn(len(worseMembers))]
				worseSolution := population[selected]

				for variable := 0; variable < variableCount; variable++ {
					current := float64(population[member][variable].X)
					worseValue := float64(worseSolution[variable].X)
					position[variable] = current + rng.Float64()*(current-rand2()*worseValue)
				}
				evaluateAndMaybeAccept(member)
			}

			// PHASE 3 — UPBRINGING
			// Make a random step whose maximum size decreases as iteration increases.
			for variable := 0; variable < variableCount; variable++ {
				current := float64(population[member][variable].X)
				randomDirection := 1 - 2*rng.Float64()
				position[variable] = current + randomDirection*upperBounds[variable]/float64(iteration)
			}
			evaluateAndMaybeAccept(member)
		}

		// Save a new global best after all members have completed this iteration.
		currentBestIndex := argMin(fitness)
		if fitness[currentBestIndex] < bestFitness {
			bestFitness = fitness[currentBestIndex]
			bestSolution = population[currentBestIndex].Clone()
			result.TimeToBest = time.Since(startTime)
		}

		// Store the best value so far, not merely the best value of this iteration.
		result.History = append(result.History, bestFitness)
	}

	result.Best = bestSolution
	result.Eval = p.Evaluate(bestSolution)
	result.TotalTime = time.Since(startTime)
	result.Evals = evaluationCount

	return result
}
