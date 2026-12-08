// Package moa solves the "optimizing student attendance" problem of the
// Operational Research TP with the Mother Optimization Algorithm (MOA).
//
//	problem.go   the data (Problem) and how it is read from the Excel file
//	solution.go  the decision variable X
//	evaluate.go  objective function Z, constraints, comparison function F
//	random.go    random feasible solutions and populations (steps 3 and 12)
//	repair.go    repair function (step 7)
//	mother.go    the MOA algorithm itself
//	export.go    results to Excel / CSV (step 17)
package moa

import (
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Sizes fixed by the subject.
const (
	NT = 3 // session types: course, worksheet, practical
	NK = 3 // time slots: morning, midday, late afternoon
)

// Upper limits used by the evaluation (it works on fixed-size arrays so it
// does not allocate memory). They are checked when the data is loaded.
const (
	MaxModules = 64
	MaxSkills  = 16
	MaxCats    = 8
)

// T is the type of session, K the time slot (both start at 0 here, the
// Excel file starts at 1).
type T int
type K int

const (
	Course T = iota
	Worksheet
	Practical
)

const (
	Morning K = iota
	Midday
	LateAfternoon
)

var TypeNames = [NT]string{"Course", "Worksheet", "Practical"}
var SlotNames = [NK]string{"Morning", "Midday", "Late afternoon"}

// Problem holds every parameter of the subject (section 2.3). Modules are
// numbered 0..N-1 in the order of the "Modules" sheet, skills 0..P-1 in the
// order of "Skills_B". Nothing is global: you can load several files.
type Problem struct {
	Source string // file the data was read from

	// modules
	ModuleNames   []string
	Category      []int     // category index (0..G-1) of each module -> cat(m,g)
	CategoryNames []string  // name of each category
	CatSize       []float64 // number of modules in each category
	Rho           []float64 // rho_m   coefficient
	G0            []float64 // G0_m    base mark

	// skills
	SkillNames []string
	B, Bmax    []float64 // B_j, Bmax_j

	// per (module, type)
	Sessions [][NT]int         // n_{m,t}
	Hours    [][NT]float64     // h_{m,t}
	Beta     [][NT]float64     // beta_{m,t}
	Gamma    [][NT]float64     // gamma_{m,t}
	A        [][NT][]float64   // A[m][t][j]
	NotRec   [][NT][NK]float64 // notRecommended(m,t,k), 0 or 1

	// global parameters
	Tau     [NT]float64 // tau_t
	Epsilon float64
	Hmax    float64
	ProdMin float64
	Lambda  float64
	Mu      float64
	Alpha   float64
}

func (p *Problem) N() int { return len(p.ModuleNames) }   // number of modules
func (p *Problem) P() int { return len(p.SkillNames) }    // number of skills
func (p *Problem) G() int { return len(p.CategoryNames) } // number of categories


// LoadProblem reads the data from an Excel file (see README for the format).
func LoadProblem(path string) (*Problem, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open data file %q: %w", path, err)
	}
	defer f.Close()
	return parseProblem(f, path)
}

// LoadProblemFrom reads the data from any reader (used by the GUI upload).
func LoadProblemFrom(r io.Reader, name string) (*Problem, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("%q is not a valid Excel file: %w", name, err)
	}
	defer f.Close()
	return parseProblem(f, name)
}

type loader struct {
	f   *excelize.File
	p   *Problem
	ids map[int]int // module number in the file (column "m") -> index 0..N-1

	params map[string]float64 // sheet "Parameters"
}

func parseProblem(f *excelize.File, source string) (*Problem, error) {
	l := &loader{f: f, p: &Problem{Source: source}, ids: map[int]int{}}
	steps := []func() error{
		l.readParameters, l.readModules, l.readSkills, l.readSessions,
		l.readSkillsA, l.readNotRecommended,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	if err := l.p.check(); err != nil {
		return nil, err
	}
	// N and P are optional in the Parameters sheet, but if they are there they must agree
	for name, got := range map[string]int{"N": l.p.N(), "P": l.p.P()} {
		if v, ok := l.params[name]; ok && int(v) != got {
			return nil, fmt.Errorf("sheet \"Parameters\" says %s = %v but the other sheets contain %d", name, v, got)
		}
	}
	return l.p, nil
}

// row is one data row of a sheet. The first error is remembered, so a row can
// be read field by field and checked once at the end.
type row struct {
	sheet string
	line  int
	cells []string
	err   error
}

func (r *row) fail(col int, what, why string) {
	if r.err == nil {
		r.err = fmt.Errorf("sheet %q, row %d: %s (column %d): %s", r.sheet, r.line, what, col+1, why)
	}
}

func (r *row) str(col int, what string) string {
	if col >= len(r.cells) || strings.TrimSpace(r.cells[col]) == "" {
		r.fail(col, what, "missing value")
		return ""
	}
	return strings.TrimSpace(r.cells[col])
}

func (r *row) num(col int, what string) float64 {
	s := r.str(col, what)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		r.fail(col, what, fmt.Sprintf("%q is not a number", s))
	}
	return v
}

func (r *row) integer(col int, what string) int {
	v := r.num(col, what)
	if v != math.Trunc(v) {
		r.fail(col, what, fmt.Sprintf("%v is not a whole number", v))
	}
	return int(v)
}

// rows returns the data rows of a sheet (header and empty rows removed).
func (l *loader) rows(sheet string) ([]*row, error) {
	all, err := l.f.GetRows(sheet)
	if err != nil {
		return nil, fmt.Errorf("the Excel file has no usable sheet named %q (%v)", sheet, err)
	}
	var out []*row
	for i, cells := range all {
		if i == 0 || len(cells) == 0 || strings.TrimSpace(cells[0]) == "" {
			continue
		}
		out = append(out, &row{sheet: sheet, line: i + 1, cells: cells})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("sheet %q has no data", sheet)
	}
	return out, nil
}

// key reads the pair (module, type) found in the first two columns.
func (l *loader) key(r *row) (m int, t T) {
	id := r.integer(0, "module number")
	ti := r.integer(1, "session type")
	idx, ok := l.ids[id]
	if !ok && r.err == nil {
		r.fail(0, "module number", fmt.Sprintf("module %d is not in the Modules sheet", id))
	}
	if (ti < 1 || ti > NT) && r.err == nil {
		r.fail(1, "session type", fmt.Sprintf("%d is not between 1 and %d", ti, NT))
	}
	return idx, T(ti - 1)
}

func (l *loader) readParameters() error {
	rows, err := l.rows("Parameters")
	if err != nil {
		return err
	}
	l.params = map[string]float64{}
	for _, r := range rows {
		name := r.str(0, "parameter name")
		l.params[name] = r.num(1, "value")
		if r.err != nil {
			return r.err
		}
	}
	p := l.p
	var missing []string
	need := func(name string) float64 {
		v, ok := l.params[name]
		if !ok {
			missing = append(missing, name)
		}
		return v
	}
	p.Hmax = need("Hmax")
	for t := 0; t < NT; t++ {
		p.Tau[t] = need(fmt.Sprintf("tau_%d", t+1))
	}
	p.Epsilon = need("epsilon")
	p.ProdMin = need("Prodmin")
	p.Lambda = need("lambda")
	p.Mu = need("mu")
	p.Alpha = need("alpha")
	if len(missing) > 0 {
		return fmt.Errorf("sheet \"Parameters\": missing parameter(s): %s", strings.Join(missing, ", "))
	}
	return nil
}

func (l *loader) readModules() error {
	rows, err := l.rows("Modules")
	if err != nil {
		return err
	}
	p := l.p
	groups := map[int]string{} // category number in the file -> name
	catOf := []int{}
	for i, r := range rows {
		id := r.integer(0, "module number")
		name := r.str(1, "module name")
		g := r.integer(2, "category number")
		gname := r.str(3, "category name")
		rho := r.num(4, "coefficient rho")
		g0 := r.num(5, "base mark G0")
		if r.err != nil {
			return r.err
		}
		if _, dup := l.ids[id]; dup {
			return fmt.Errorf("sheet \"Modules\": module number %d appears twice", id)
		}
		l.ids[id] = i
		groups[g] = gname
		catOf = append(catOf, g)
		p.ModuleNames = append(p.ModuleNames, name)
		p.Rho = append(p.Rho, rho)
		p.G0 = append(p.G0, g0)
	}
	// category numbers -> dense indexes 0..G-1 (in increasing order)
	nums := make([]int, 0, len(groups))
	for g := range groups {
		nums = append(nums, g)
	}
	sort.Ints(nums)
	dense := map[int]int{}
	for i, g := range nums {
		dense[g] = i
		p.CategoryNames = append(p.CategoryNames, groups[g])
	}
	p.CatSize = make([]float64, len(nums))
	for _, g := range catOf {
		p.Category = append(p.Category, dense[g])
		p.CatSize[dense[g]]++
	}
	return nil
}

func (l *loader) readSkills() error {
	rows, err := l.rows("Skills_B")
	if err != nil {
		return err
	}
	p := l.p
	for _, r := range rows {
		name := r.str(1, "skill name")
		b := r.num(2, "minimum level B")
		bmax := r.num(3, "maximum level Bmax")
		if r.err != nil {
			return r.err
		}
		p.SkillNames = append(p.SkillNames, name)
		p.B = append(p.B, b)
		p.Bmax = append(p.Bmax, bmax)
	}
	return nil
}

// forEachPair reads a sheet whose first two columns are (module, type) and
// checks that every pair appears exactly once.
func (l *loader) forEachPair(sheet string, read func(r *row, m int, t T)) error {
	rows, err := l.rows(sheet)
	if err != nil {
		return err
	}
	seen := make([][NT]bool, l.p.N())
	for _, r := range rows {
		m, t := l.key(r)
		if r.err != nil {
			return r.err
		}
		if seen[m][t] {
			return fmt.Errorf("sheet %q, row %d: module %q type %d appears twice", sheet, r.line, l.p.ModuleNames[m], t+1)
		}
		seen[m][t] = true
		read(r, m, t)
		if r.err != nil {
			return r.err
		}
	}
	for m := range seen {
		for t := range seen[m] {
			if !seen[m][t] {
				return fmt.Errorf("sheet %q: no row for module %q, type %d", sheet, l.p.ModuleNames[m], t+1)
			}
		}
	}
	return nil
}

func (l *loader) readSessions() error {
	p := l.p
	p.Sessions = make([][NT]int, p.N())
	p.Hours = make([][NT]float64, p.N())
	p.Beta = make([][NT]float64, p.N())
	p.Gamma = make([][NT]float64, p.N())
	return l.forEachPair("Sessions", func(r *row, m int, t T) {
		p.Sessions[m][t] = r.integer(3, "number of sessions n")
		p.Hours[m][t] = r.num(4, "duration h")
		p.Beta[m][t] = r.num(5, "bonus beta")
		p.Gamma[m][t] = r.num(6, "gain gamma")
	})
}

func (l *loader) readSkillsA() error {
	p := l.p
	p.A = make([][NT][]float64, p.N())
	return l.forEachPair("Skills_A", func(r *row, m int, t T) {
		p.A[m][t] = make([]float64, p.P())
		for j := range p.A[m][t] {
			p.A[m][t][j] = r.num(2+j, "contribution to "+p.SkillNames[j])
		}
	})
}

func (l *loader) readNotRecommended() error {
	p := l.p
	p.NotRec = make([][NT][NK]float64, p.N())
	return l.forEachPair("NotRecommended", func(r *row, m int, t T) {
		for k := 0; k < NK; k++ {
			if r.num(2+k, SlotNames[k]) != 0 {
				p.NotRec[m][t][k] = 1
			}
		}
	})
}

// check rejects data that the algorithm cannot work with.
func (p *Problem) check() error {
	switch {
	case p.N() > MaxModules:
		return fmt.Errorf("%d modules, the maximum is %d", p.N(), MaxModules)
	case p.P() > MaxSkills:
		return fmt.Errorf("%d skills, the maximum is %d", p.P(), MaxSkills)
	case p.G() > MaxCats:
		return fmt.Errorf("%d categories, the maximum is %d", p.G(), MaxCats)
	}
	sumRho := 0.0
	for m := range p.ModuleNames {
		sumRho += p.Rho[m]
		for t := 0; t < NT; t++ {
			if p.Sessions[m][t] < 1 {
				return fmt.Errorf("module %q, type %d: the number of sessions n must be at least 1", p.ModuleNames[m], t+1)
			}
		}
	}
	if sumRho <= 0 {
		return fmt.Errorf("the coefficients rho must have a positive sum")
	}
	for j := range p.SkillNames {
		if p.B[j] > p.Bmax[j] {
			return fmt.Errorf("skill %q: B (%v) is larger than Bmax (%v)", p.SkillNames[j], p.B[j], p.Bmax[j])
		}
	}
	return nil
}
