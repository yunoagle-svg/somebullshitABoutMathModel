// Command line and GUI entry point.
//
//	go run .                                  run MOA on OR_TP_data.xlsx and print the result
//	go run . -data other.xlsx                 use another data file
//	go run . -pop 10 -iter 100 -seed 1        change the settings
//	go run . -out results.xlsx                also export the results (.xlsx or .csv)
//	go run . -gui                             open the graphical interface (http://127.0.0.1:8080)
package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"MOA-GO/gui"
	"MOA-GO/moa"
)

func main() {
	def := moa.DefaultConfig()
	data := flag.String("data", "OR_TP_data.xlsx", "Excel data file")
	pop := flag.Int("pop", def.PopSize, "population size")
	iter := flag.Int("iter", def.Iterations, "number of iterations")
	repair := flag.Int("repair", def.RepairIter, "repair effort (moves per candidate)")
	seed := flag.Int64("seed", 0, "random seed (0 = random)")
	out := flag.String("out", "", "export the results to this file (.xlsx or .csv)")
	useGUI := flag.Bool("gui", false, "start the graphical interface")
	addr := flag.String("addr", "127.0.0.1:8080", "address of the graphical interface")
	flag.Parse()

	if *useGUI {
		fmt.Println("GUI running on http://" + *addr + "  (Ctrl+C to stop)")
		log.Fatal(gui.Serve(*addr, *data))
	}

	p, err := moa.LoadProblem(*data)
	if err != nil {
		fail(err)
	}
	res, err := moa.Run(p, moa.Config{PopSize: *pop, Iterations: *iter, RepairIter: *repair, Seed: *seed})
	if err != nil {
		fail(err)
	}
	printResult(res)

	if *out != "" {
		files, err := res.Save(*out)
		if err != nil {
			fail(err)
		}
		fmt.Println("\nResults saved:", files)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}

// printResult shows the best solution, its cost, the mark of each module, the
// average, the productivity and the level of each skill (step 11 of the subject).
func printResult(r *moa.Result) {
	p, e := r.Problem, r.Eval
	fmt.Printf("data: %s | population %d | iterations %d | seed %d\n",
		p.Source, r.Config.PopSize, r.Config.Iterations, r.Config.Seed)
	fmt.Printf("best F of the initial population = %.4f\n", r.InitialBestF)
	fmt.Printf("MOA: best F = %.4f | feasible = %v | time to best = %v | total = %v | evaluations = %d\n",
		e.F, e.Feasible(), r.TimeToBest.Round(1e6), r.TotalTime.Round(1e6), r.Evals)
	fmt.Printf("average mark = %.3f | productivity = %.1f (min %.0f) | hours = %.1f (max %.0f)\n",
		e.AvgMark, e.Prod, p.ProdMin, e.Hours, p.Hmax)
	fmt.Println("estimated mark of each module:")
	for m, name := range p.ModuleNames {
		fmt.Printf("  %-32s %.2f\n", name, e.Marks[m])
	}
	fmt.Println("level of each skill:")
	for j, name := range p.SkillNames {
		fmt.Printf("  %-32s L = %.1f  in [%.0f, %.0f]\n", name, e.Levels[j], p.B[j], p.Bmax[j])
	}
}
