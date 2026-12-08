# MOA-Go: student attendance optimizer

Operational Research TP: choose how many sessions of each module and type the student
attends in each time slot, to maximize the average mark and the productivity while
respecting the constraints. Solved with the **Mother Optimization Algorithm (MOA)**.

## Run

```
go run .                              # run on OR_TP_data.xlsx, print the result
go run . -data other.xlsx             # use another data file
go run . -pop 10 -iter 100 -seed 1    # settings (seed 0 = random)
go run . -out results.xlsx            # also export (.xlsx = one file, .csv = one file per table)
go run . -gui                         # graphical interface on http://127.0.0.1:8080
go test ./...                         # tests
```

In the GUI you can type the path of a data file or choose an Excel file, set the
population, iterations, repair effort and seed, run, see the results and download them
as Excel or CSV (zip).

## Structure

```
main.go           command line (flags) and start of the GUI
moa/
  problem.go      Problem = all the data; loading from Excel (LoadProblem)
  solution.go     Cell, Solution: the decision variable X
  evaluate.go     objective Z, constraints, comparison function F (one pass, no copies)
  random.go       random feasible solution and population (steps 3, 12)
  repair.go       repair function (step 7)
  mother.go       the MOA algorithm (Run, MOA)
  export.go       export to Excel / CSV (step 17)
  moa_test.go     tests
gui/
  gui.go          small web server (API + export)
  index.html      the page
```

## Data file format

Excel file with these sheets (first row = header). Modules are numbered in column `m`;
types and slots start at 1.

| Sheet | Columns |
|---|---|
| Parameters | parameter, value: `Hmax`, `tau_1`, `tau_2`, `tau_3`, `epsilon`, `Prodmin`, `lambda`, `mu`, `alpha` (`N` and `P` optional) |
| Modules | m, name, category_g, category_name, rho, G0 |
| Skills_B | j, skill_name, B_j, Bmax_j |
| Sessions | m, t, type_name, n_mt, h_mt, beta_mt, gamma_mt |
| Skills_A | m, t, j1 ... jP |
| NotRecommended | m, t, k1, k2, k3 |

The program checks the file when loading and says exactly which sheet and row is wrong.
Limits: 64 modules, 16 skills, 8 categories. If the constraints cannot be satisfied together
(for example Hmax too small) it stops with an explanation after about a second.

## Using the code

```go
p, err := moa.LoadProblem("OR_TP_data.xlsx")
res, err := moa.Run(p, moa.Config{PopSize: 5, Iterations: 50, RepairIter: 1500})
fmt.Println(res.Eval.F, res.Eval.AvgMark, res.Eval.Feasible())

// the same initial population for several algorithms:
rng := rand.New(rand.NewSource(1))
pop, _ := p.GeneratePopulation(10, rng)
res = p.MOA(pop, moa.Config{Iterations: 100, RepairIter: 1500}, rng)

p.Evaluate(x)   // everything about a solution: marks, average, productivity, levels, violations, Z, F
p.F(x)          // comparison function F = Z + alpha * violations
p.Feasible(x)
p.RandomFeasible(rng)
p.Repair(x, rng, 1500)
res.Save("results.xlsx")
```
