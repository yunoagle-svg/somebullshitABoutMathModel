package gui

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func post(t *testing.T, srv *httptest.Server, fields map[string]string) (*http.Response, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	w.Close()
	resp, err := http.Post(srv.URL+"/api/run", w.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func TestRunAndExport(t *testing.T) {
	srv := httptest.NewServer(newServer("../OR_TP_data.xlsx").routes())
	defer srv.Close()

	// export before any run is refused
	if r, _ := http.Get(srv.URL + "/api/export?format=xlsx"); r.StatusCode != 400 {
		t.Errorf("export before a run: status %d, want 400", r.StatusCode)
	}

	resp, out := post(t, srv, map[string]string{"iter": "3", "pop": "3", "repair": "300", "seed": "5"})
	if resp.StatusCode != 200 {
		t.Fatalf("run failed: %v", out)
	}
	// the page reads these exact names
	tables, _ := out["tables"].([]any)
	names := map[string]int{}
	for _, tb := range tables {
		m := tb.(map[string]any)
		rows, _ := m["rows"].([]any)
		names[m["name"].(string)] = len(rows)
	}
	for _, want := range []string{"Summary", "Modules", "Skills", "Solution", "Convergence"} {
		if names[want] == 0 {
			t.Errorf("table %q missing or empty in the response: %v", want, names)
		}
	}
	if out["feasible"] != true {
		t.Errorf("feasible = %v", out["feasible"])
	}

	for _, format := range []string{"xlsx", "csv"} {
		r, err := http.Get(srv.URL + "/api/export?format=" + format)
		if err != nil || r.StatusCode != 200 {
			t.Errorf("export %s failed: %v %v", format, err, r)
		}
	}

	if resp, out := post(t, srv, map[string]string{"path": "missing.xlsx"}); resp.StatusCode != 400 || out["error"] == nil {
		t.Errorf("a missing data file must give a 400 error, got %d %v", resp.StatusCode, out)
	}
	if resp, _ := post(t, srv, map[string]string{"pop": "abc"}); resp.StatusCode != 400 {
		t.Errorf("a bad number must give a 400 error, got %d", resp.StatusCode)
	}
}
