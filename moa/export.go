package moa

import (
	"archive/zip"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Step 17: export the results to Excel or CSV.
//
// Both formats are built from the same Tables(): an Excel file gets one sheet
// per table, CSV gets one file per table (name_Table.csv).

// Table is a named table of values.
type Table struct {
	Name   string   `json:"name"`
	Header []string `json:"header"`
	Rows   [][]any  `json:"rows"`
}

func round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// Tables returns the results as tables: Summary, Modules, Skills, Solution, Convergence.
func (r *Result) Tables() []Table {
	p, e := r.Problem, r.Eval

	summary := Table{Name: "Summary", Header: []string{"Item", "Value"}, Rows: [][]any{
		{"Data file", p.Source},
		{"Population size", r.Config.PopSize},
		{"Iterations", r.Config.Iterations},
		{"Repair effort", r.Config.RepairIter},
		{"Seed", r.Config.Seed},
		{"Feasible", yesNo(e.Feasible())},
		{"Best F", round4(e.F)},
		{"Objective Z", round4(e.Z)},
		{"Average mark", round4(e.AvgMark)},
		{"Productivity", round4(e.Prod)},
		{"Prodmin", p.ProdMin},
		{"Hours", round4(e.Hours)},
		{"Hmax", p.Hmax},
		{"Sessions in not-recommended slots", e.Pen},
		{"Best F of the initial population", round4(r.InitialBestF)},
		{"Time to best (s)", round4(r.TimeToBest.Seconds())},
		{"Total time (s)", round4(r.TotalTime.Seconds())},
		{"Evaluations", r.Evals},
	}}

	modules := Table{Name: "Modules", Header: []string{"Module", "Category", "Coefficient", "Estimated mark"}}
	for t := 0; t < NT; t++ {
		modules.Header = append(modules.Header, TypeNames[t]+" attended", TypeNames[t]+" scheduled")
	}
	for m, name := range p.ModuleNames {
		row := []any{name, p.CategoryNames[p.Category[m]], p.Rho[m], round4(e.Marks[m])}
		for t := T(0); t < NT; t++ {
			row = append(row, r.Best.Attended(m, t), p.Sessions[m][t])
		}
		modules.Rows = append(modules.Rows, row)
	}

	skills := Table{Name: "Skills", Header: []string{"Skill", "Level reached", "B (minimum)", "Bmax (maximum)", "Within limits"}}
	for j, name := range p.SkillNames {
		ok := e.Levels[j] >= p.B[j]-1e-9 && e.Levels[j] <= p.Bmax[j]+1e-9
		skills.Rows = append(skills.Rows, []any{name, round4(e.Levels[j]), p.B[j], p.Bmax[j], yesNo(ok)})
	}

	solution := Table{Name: "Solution", Header: []string{"Module", "Type"}}
	solution.Header = append(solution.Header, SlotNames[:]...)
	solution.Header = append(solution.Header, "Total attended", "Scheduled", "Attendance rate")
	for m, name := range p.ModuleNames {
		for t := T(0); t < NT; t++ {
			row := []any{name, TypeNames[t]}
			for k := K(0); k < NK; k++ {
				row = append(row, r.Best.Get(m, t, k))
			}
			tot, n := r.Best.Attended(m, t), p.Sessions[m][t]
			row = append(row, tot, n, round4(float64(tot)/float64(n)))
			solution.Rows = append(solution.Rows, row)
		}
	}

	conv := Table{Name: "Convergence", Header: []string{"Iteration", "Best F"}}
	for i, f := range r.History {
		conv.Rows = append(conv.Rows, []any{i + 1, round4(f)})
	}
	return []Table{summary, modules, skills, solution, conv}
}

// WriteXLSX writes the results as an Excel file (one sheet per table).
func (r *Result) WriteXLSX(w io.Writer) error {
	f := excelize.NewFile()
	defer f.Close()
	bold, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return err
	}
	for i, tb := range r.Tables() {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", tb.Name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(tb.Name); err != nil {
			return err
		}
		put := func(col, row int, v any) error {
			cell, err := excelize.CoordinatesToCellName(col+1, row+1)
			if err != nil {
				return err
			}
			return f.SetCellValue(tb.Name, cell, v)
		}
		for c, h := range tb.Header {
			if err := put(c, 0, h); err != nil {
				return err
			}
		}
		for rr, row := range tb.Rows {
			for c, v := range row {
				if err := put(c, rr+1, v); err != nil {
					return err
				}
			}
		}
		last, _ := excelize.CoordinatesToCellName(len(tb.Header), 1)
		if err := f.SetCellStyle(tb.Name, "A1", last, bold); err != nil {
			return err
		}
		if err := f.SetColWidth(tb.Name, "A", "A", 34); err != nil {
			return err
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return err
	}
	_, err = w.Write(buf.Bytes())
	return err
}

func csvText(v any) string {
	if x, ok := v.(float64); ok {
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

func (t Table) writeCSV(w io.Writer) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(t.Header); err != nil {
		return err
	}
	for _, row := range t.Rows {
		rec := make([]string, len(row))
		for i, v := range row {
			rec[i] = csvText(v)
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteCSVZip writes every table as a CSV file inside a zip archive.
func (r *Result) WriteCSVZip(w io.Writer) error {
	zw := zip.NewWriter(w)
	for _, tb := range r.Tables() {
		fw, err := zw.Create(tb.Name + ".csv")
		if err != nil {
			return err
		}
		if err := tb.writeCSV(fw); err != nil {
			return err
		}
	}
	return zw.Close()
}

// Save exports the results to path. The extension decides the format:
// ".xlsx" gives one Excel file, ".csv" gives one CSV file per table
// (results.csv -> results_Summary.csv, results_Modules.csv, ...).
// It returns the files written.
func (r *Result) Save(path string) ([]string, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".xlsx":
		f, err := os.Create(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		if err := r.WriteXLSX(f); err != nil {
			return nil, err
		}
		return []string{path}, f.Close()
	case ".csv":
		base := strings.TrimSuffix(path, filepath.Ext(path))
		var files []string
		for _, tb := range r.Tables() {
			name := base + "_" + tb.Name + ".csv"
			f, err := os.Create(name)
			if err != nil {
				return files, err
			}
			err = tb.writeCSV(f)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return files, err
			}
			files = append(files, name)
		}
		return files, nil
	}
	return nil, fmt.Errorf("unknown export format %q: use a file ending in .xlsx or .csv", filepath.Ext(path))
}
