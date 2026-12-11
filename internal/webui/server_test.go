package webui

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"chmethod_lab2/internal/numerics"
)

func TestHTTP(t *testing.T) {
	h := Handler()
	input, _ := json.Marshal(numerics.DefaultInterpolation())
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/", "", 200}, {"GET", "/app.js", "", 200}, {"GET", "/style.css", "", 200}, {"GET", "/api/defaults", "", 200},
		{"POST", "/api/interpolate", string(input), 200}, {"POST", "/api/interpolate", "{}", 400},
		{"POST", "/api/integrate", `{"a":-0.75,"b":0.75,"n":8,"order":8,"tolerance":0.000001,"method":"gauss"}`, 200},
		{"POST", "/api/integrate", "{}{}", 400}, {"POST", "/api/integrate", `{"unknown":1}`, 400}, {"GET", "/missing", "", 404},
	} {
		t.Run(tc.method+tc.path+tc.body[:min(len(tc.body), 12)], func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestRequestedValuesOnly(t *testing.T) {
	for _, mode := range []string{"interpolation", "differentiation"} {
		in := numerics.DefaultInterpolation()
		in.Mode, in.Degree = mode, 1
		body, _ := json.Marshal(in)
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/api/interpolate", bytes.NewReader(body)))
		var res struct{ Rows, Curve []map[string]float64 }
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || len(res.Rows) != 21 || len(res.Curve) != 401 {
			t.Fatalf("%s: %v", mode, err)
		}
		for _, r := range append(res.Rows, res.Curve...) {
			for _, key := range []string{"value", "exact", "error", "first", "second", "exactFirst", "exactSecond", "errorFirst", "errorSecond"} {
				want := (mode == "interpolation") == (key == "value" || key == "exact" || key == "error")
				if _, ok := r[key]; ok != want {
					t.Fatalf("%s: %s present=%v", mode, key, ok)
				}
			}
			if mode == "differentiation" && r["second"] != 0 {
				t.Fatal("linear polynomial has nonzero second derivative")
			}
		}
	}
}
