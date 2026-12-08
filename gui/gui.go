// Package gui is a small graphical interface: a local web page served by the
// program itself (no extra library, nothing to install). Start it with
// `go run . -gui` and open the address it prints.
package gui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"MOA-GO/moa"
)

//go:embed index.html
var indexHTML []byte

type server struct {
	defaultData string // data file proposed in the page

	mu   sync.Mutex
	last *moa.Result // last result, for the export buttons
}

// Serve starts the interface on addr (keep it on 127.0.0.1: the page can read
// any file path of this computer).
func Serve(addr, defaultData string) error {
	return http.ListenAndServe(addr, newServer(defaultData).routes())
}

func newServer(defaultData string) *server { return &server{defaultData: defaultData} }

func (s *server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.page)
	mux.HandleFunc("/api/info", s.info)
	mux.HandleFunc("/api/run", s.run)
	mux.HandleFunc("/api/export", s.export)
	return mux
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(indexHTML)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// /api/info: default values of the form
func (s *server) info(w http.ResponseWriter, r *http.Request) {
	c := moa.DefaultConfig()
	writeJSON(w, 200, map[string]any{
		"data": s.defaultData, "pop": c.PopSize, "iter": c.Iterations, "repair": c.RepairIter,
	})
}

// intField reads an integer form field, with a default when it is empty.
func intField(r *http.Request, name string, def int) (int, error) {
	v := strings.TrimSpace(r.FormValue(name))
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %q is not a whole number", name, v)
	}
	return n, nil
}

// /api/run: load the data (uploaded file or path), run MOA, return the results.
func (s *server) run(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, 405, fmt.Errorf("use POST"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeError(w, 400, err)
		return
	}

	cfg := moa.DefaultConfig()
	var err error
	if cfg.PopSize, err = intField(r, "pop", cfg.PopSize); err != nil {
		writeError(w, 400, err)
		return
	}
	if cfg.Iterations, err = intField(r, "iter", cfg.Iterations); err != nil {
		writeError(w, 400, err)
		return
	}
	if cfg.RepairIter, err = intField(r, "repair", cfg.RepairIter); err != nil {
		writeError(w, 400, err)
		return
	}
	seed, err := intField(r, "seed", 0)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	cfg.Seed = int64(seed)

	var p *moa.Problem
	if file, header, ferr := r.FormFile("file"); ferr == nil {
		defer file.Close()
		p, err = moa.LoadProblemFrom(file, header.Filename)
	} else {
		path := strings.TrimSpace(r.FormValue("path"))
		if path == "" {
			path = s.defaultData
		}
		p, err = moa.LoadProblem(path)
	}
	if err != nil {
		writeError(w, 400, err)
		return
	}

	res, err := moa.Run(p, cfg)
	if err != nil {
		writeError(w, 400, err)
		return
	}
	s.mu.Lock()
	s.last = res
	s.mu.Unlock()

	e := res.Eval
	writeJSON(w, 200, map[string]any{
		"source":       p.Source,
		"feasible":     e.Feasible(),
		"bestF":        e.F,
		"initialBestF": res.InitialBestF,
		"avgMark":      e.AvgMark,
		"prod":         e.Prod,
		"prodMin":      p.ProdMin,
		"hours":        e.Hours,
		"hmax":         p.Hmax,
		"timeToBest":   res.TimeToBest.Seconds(),
		"totalTime":    res.TotalTime.Seconds(),
		"evals":        res.Evals,
		"seed":         res.Config.Seed,
		"history":      res.History,
		"tables":       res.Tables(),
	})
}

// /api/export?format=xlsx|csv: download the last result.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	res := s.last
	s.mu.Unlock()
	if res == nil {
		http.Error(w, "run the algorithm first", http.StatusBadRequest)
		return
	}
	switch r.URL.Query().Get("format") {
	case "xlsx":
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="moa_results.xlsx"`)
		if err := res.WriteXLSX(w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	case "csv":
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="moa_results_csv.zip"`)
		if err := res.WriteCSVZip(w); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	default:
		http.Error(w, "format must be xlsx or csv", http.StatusBadRequest)
	}
}
