package moa

import (
	"archive/zip"
	"bytes"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

const dataFile = "../OR_TP_data.xlsx"

func load(t *testing.T) *Problem {
	t.Helper()
	p, err := LoadProblem(dataFile)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-4 {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestLoad(t *testing.T) {
	p := load(t)
	if p.N() != 15 || p.P() != 5 || p.G() != 3 {
		t.Fatalf("N,P,G = %d,%d,%d, want 15,5,3", p.N(), p.P(), p.G())
	}
	// module 1 (index 0), as in the Excel file
	if p.Sessions[0][Course] != 10 || p.Hours[0][Practical] != 3 || p.Beta[0][Course] != 4.2 ||
		p.Gamma[0][Worksheet] != 1.21 || p.G0[0] != 9 || p.Rho[0] != 5 {
		t.Errorf("module 1 not read correctly")
	}
	if p.A[0][Course][0] != 3.2 || p.A[0][Course][3] != 0.9 {
		t.Errorf("A not read correctly: %v", p.A[0][Course])
	}
	if p.NotRec[1][Course][LateAfternoon] != 1 || p.NotRec[1][Course][Morning] != 0 {
		t.Errorf("notRecommended not read correctly")
	}
	if p.Hmax != 579 || p.Tau[Practical] != 1 || p.Epsilon != 0.5 || p.ProdMin != 360 ||
		p.Lambda != 0.05 || p.Mu != 0.01 || p.Alpha != 50 {
		t.Errorf("global parameters not read correctly")
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := LoadProblem("does_not_exist.xlsx"); err == nil {
		t.Error("a missing file must give an error")
	}
	if _, err := LoadProblemFrom(bytes.NewReader([]byte("not excel")), "bad.xlsx"); err == nil {
		t.Error("a file that is not Excel must give an error")
	}
	// an Excel file without the expected sheets
	f := excelize.NewFile()
	var buf bytes.Buffer
	b, _ := f.WriteToBuffer()
	buf.Write(b.Bytes())
	if _, err := LoadProblemFrom(&buf, "empty.xlsx"); err == nil {
		t.Error("a file without the data sheets must give an error")
	}
}

// Values checked against an independent calculation of the formulas of the subject.
func TestEvaluateKnownValues(t *testing.T) {
	p := load(t)

	// A: full attendance, sessions spread evenly over the slots
	a := NewSolution(p)
	// B: a fixed pseudo-random pattern
	b := NewSolution(p)
	for _, c := range a {
		n := p.Sessions[c.Module][c.Type]
		extra := 0
		if int(c.Slot) < n%3 {
			extra = 1
		}
		a.Set(c.Module, c.Type, c.Slot, n/3+extra)
		b.Set(c.Module, c.Type, c.Slot, (c.Module*7+int(c.Type)*3+int(c.Slot)*5)%4)
	}

	e := p.Evaluate(a)
	near(t, "A mark of module 1", e.Marks[0], 18.2)
	near(t, "A average", e.AvgMark, 16.494444)
	near(t, "A productivity", e.Prod, 482.53)
	near(t, "A penalty", e.Pen, 83)
	near(t, "A hours", e.Hours, 687)
	for j, want := range []float64{581.8, 661.8, 370.6, 542.4, 348.7} {
		near(t, "A level", e.Levels[j], want)
	}
	near(t, "A Z", e.Z, -17.169744)
	near(t, "A skills violation", e.Viol.Skills, 257.3)
	near(t, "A workload violation", e.Viol.Workload, 108)
	near(t, "A total violation", e.Viol.Total(), 365.3)
	near(t, "A F", e.F, 18247.830256)
	if e.Feasible() {
		t.Error("full attendance must not be feasible (687 h > Hmax)")
	}

	e = p.Evaluate(b)
	near(t, "B mark of module 1", e.Marks[0], 12.726667)
	near(t, "B average", e.AvgMark, 12.586424)
	near(t, "B productivity", e.Prod, 240.57)
	near(t, "B penalty", e.Pen, 34)
	near(t, "B Z", e.Z, -13.292124)
	near(t, "B skills violation", e.Viol.Skills, 861.8)
	near(t, "B rate violation", e.Viol.Rate, 12.904762)
	near(t, "B prod violation", e.Viol.Prod, 119.43)
	near(t, "B total violation", e.Viol.Total(), 994.134762)
	near(t, "B F", e.F, 49693.445971)
	near(t, "F() = Evaluate().F", p.F(b), e.F)
}

func TestRandomFeasibleAndRepair(t *testing.T) {
	p := load(t)
	rng := rand.New(rand.NewSource(1))
	pop, err := p.GeneratePopulation(5, rng)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range pop {
		if len(s) != p.N()*NT*NK {
			t.Fatalf("solution %d has %d cells", i, len(s))
		}
		if !p.Feasible(s) {
			t.Errorf("solution %d of the population is not feasible", i)
		}
	}

	// a feasible solution damaged a little can be repaired
	s := pop[0].Clone()
	s.Set(0, Course, Morning, s.Get(0, Course, Morning)+3)
	if p.Feasible(s) {
		t.Fatal("the damaged solution should not be feasible")
	}
	if !p.Repair(s, rng, 20000) || !p.Feasible(s) {
		t.Error("Repair did not bring the solution back")
	}
}

func TestImpossibleDataGivesError(t *testing.T) {
	p := load(t)
	p.Hmax = 10 // nobody can follow even the practicals in 10 hours
	if _, err := p.RandomFeasible(rand.New(rand.NewSource(1))); err == nil {
		t.Error("impossible constraints must give an error, not loop forever")
	}
}

func TestMOA(t *testing.T) {
	p := load(t)
	cfg := Config{PopSize: 5, Iterations: 20, RepairIter: 1500, Seed: 42}
	res, err := Run(p, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Eval.Feasible() {
		t.Error("the best solution must be feasible")
	}
	if res.Eval.F > res.InitialBestF {
		t.Errorf("MOA made things worse: %v > %v", res.Eval.F, res.InitialBestF)
	}
	if len(res.History) != 20 {
		t.Errorf("history has %d points, want 20", len(res.History))
	}
	for i := 1; i < len(res.History); i++ {
		if res.History[i] > res.History[i-1] {
			t.Fatal("the best F must never increase")
		}
	}
	if _, err := Run(p, Config{PopSize: 1, Iterations: 1}); err == nil {
		t.Error("population size 1 must be rejected")
	}
}

func TestExport(t *testing.T) {
	p := load(t)
	res, err := Run(p, Config{PopSize: 3, Iterations: 3, RepairIter: 500, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()

	files, err := res.Save(filepath.Join(dir, "r.xlsx"))
	if err != nil || len(files) != 1 {
		t.Fatalf("xlsx export: %v %v", files, err)
	}
	f, err := excelize.OpenFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := f.GetSheetList(); len(got) != 5 {
		t.Errorf("sheets = %v, want 5", got)
	}
	rows, _ := f.GetRows("Solution")
	if len(rows) != 1+p.N()*NT {
		t.Errorf("Solution sheet has %d rows, want %d", len(rows), 1+p.N()*NT)
	}

	files, err = res.Save(filepath.Join(dir, "r.csv"))
	if err != nil || len(files) != 5 {
		t.Fatalf("csv export: %v %v", files, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "r_Modules.csv")); err != nil {
		t.Error(err)
	}
	if _, err := res.Save(filepath.Join(dir, "r.txt")); err == nil {
		t.Error("an unknown extension must give an error")
	}

	var buf bytes.Buffer
	if err := res.WriteCSVZip(&buf); err != nil {
		t.Fatal(err)
	}
	if zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err != nil || len(zr.File) != 5 {
		t.Errorf("zip export failed: %v", err)
	}
}

func BenchmarkF(b *testing.B) {
	p, err := LoadProblem(dataFile)
	if err != nil {
		b.Fatal(err)
	}
	s, _ := p.RandomFeasible(rand.New(rand.NewSource(1)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.F(s)
	}
}
