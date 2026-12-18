package playground

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func request(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		if method == http.MethodPost && strings.HasPrefix(body, "{") {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	rec := httptest.NewRecorder()
	NewHandler().ServeHTTP(rec, req)
	return rec
}

func runRequest(t *testing.T, code string) RunResponse {
	t.Helper()
	body, err := json.Marshal(RunRequest{Code: code})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := request(t, http.MethodPost, "/api/run", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var res RunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode response: %v (body %s)", err, rec.Body.String())
	}
	return res
}

func TestStaticAssets(t *testing.T) {
	rec := request(t, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<textarea") {
		t.Fatalf("GET / = %d, body length %d", rec.Code, rec.Body.Len())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("index content-type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "/app.js") || !strings.Contains(rec.Body.String(), "/styles.css") {
		t.Error("index.html is missing asset links")
	}
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/app.js", "EXAMPLES"},
		{"/styles.css", "--accent"},
		{"/favicon.svg", "<svg"},
	} {
		rec := request(t, http.MethodGet, tc.path, "")
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d", tc.path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("GET %s missing %q", tc.path, tc.want)
		}
	}
}

func TestHealthz(t *testing.T) {
	rec := request(t, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("healthz = %d %q", rec.Code, rec.Body.String())
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := request(t, http.MethodGet, "/", "")
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff header")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("missing frame deny header")
	}
	if rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Error("missing referrer policy")
	}
}

func TestRunSuccess(t *testing.T) {
	res := runRequest(t, "print(1 + 2 * 3);\nlet xs = [1, 2, 3];\nprint(len(xs));\n")
	if !res.OK {
		t.Fatalf("expected ok, got error %q", res.Error)
	}
	if res.Output != "7\n3\n" {
		t.Errorf("output = %q", res.Output)
	}
	if res.Steps <= 0 {
		t.Errorf("steps = %d, want > 0", res.Steps)
	}
	if res.DurationMS < 0 {
		t.Errorf("duration = %v", res.DurationMS)
	}
	if res.Error != "" {
		t.Errorf("error = %q, want empty", res.Error)
	}
}

func TestRunErrorsKeepPartialOutput(t *testing.T) {
	res := runRequest(t, "print(\"before\");\nprint(1 / 0);\n")
	if res.OK {
		t.Fatal("expected failure")
	}
	if res.Output != "before\n" {
		t.Errorf("partial output = %q", res.Output)
	}
	if !strings.Contains(res.Error, "runtime error: division by zero") || !strings.Contains(res.Error, "at <main> (line 2)") {
		t.Errorf("error = %q", res.Error)
	}

	res = runRequest(t, "let x = ;")
	if res.OK || !strings.Contains(res.Error, "parse error at line 1") {
		t.Errorf("parse error response = %+v", res)
	}

	res = runRequest(t, "print(missing);")
	if res.OK || !strings.Contains(res.Error, "compile error at line 1") {
		t.Errorf("compile error response = %+v", res)
	}
}

func TestRunStepLimit(t *testing.T) {
	start := time.Now()
	res := runRequest(t, "while (true) {}\n")
	elapsed := time.Since(start)
	if res.OK {
		t.Fatal("expected step limit failure")
	}
	if !strings.Contains(res.Error, "execution limit exceeded") {
		t.Errorf("error = %q", res.Error)
	}
	if elapsed > 3*time.Second {
		t.Errorf("limit took too long: %v", elapsed)
	}
	if res.Steps != RunMaxSteps+1 {
		t.Errorf("steps = %d, want %d", res.Steps, RunMaxSteps+1)
	}
}

func TestRunOutputLimit(t *testing.T) {
	res := runRequest(t, "while (true) { print(\"0123456789\"); }\n")
	if res.OK || !strings.Contains(res.Error, "output limit exceeded") {
		t.Errorf("response = %+v", res)
	}
	if len(res.Output) > RunMaxOutput {
		t.Errorf("output length %d exceeds limit %d", len(res.Output), RunMaxOutput)
	}
}

func TestRunCallDepthLimit(t *testing.T) {
	res := runRequest(t, "fn f(n) { return f(n + 1); }\nf(0);\n")
	if res.OK || !strings.Contains(res.Error, "stack overflow: maximum call depth") {
		t.Errorf("response = %+v", res)
	}
}

func TestRunEmptyCode(t *testing.T) {
	res := runRequest(t, "")
	if !res.OK || res.Output != "" {
		t.Errorf("response = %+v", res)
	}
}

func TestRunBadRequests(t *testing.T) {
	rec := request(t, http.MethodPost, "/api/run", "{not json")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid JSON status = %d", rec.Code)
	}
	var res RunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.OK || !strings.Contains(res.Error, "invalid JSON") {
		t.Errorf("invalid JSON response = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRunCodeTooLarge(t *testing.T) {
	big := strings.Repeat("a", MaxCodeBytes+10)
	body, _ := json.Marshal(RunRequest{Code: big})
	rec := request(t, http.MethodPost, "/api/run", string(body))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized code status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestRunBodyTooLarge(t *testing.T) {
	body := `{"code":"` + strings.Repeat("a", MaxBodyBytes+100) + `"}`
	rec := request(t, http.MethodPost, "/api/run", body)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var res RunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.OK {
		t.Errorf("oversized body response = %s", rec.Body.String())
	}
}

func TestMethodNotAllowed(t *testing.T) {
	if rec := request(t, http.MethodGet, "/api/run", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /api/run = %d, want 405", rec.Code)
	}
	if rec := request(t, http.MethodPost, "/", "{}"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST / = %d, want 405", rec.Code)
	}
}

func TestConcurrentRuns(t *testing.T) {
	h := NewHandler()
	body, _ := json.Marshal(RunRequest{Code: "print(6 * 7);\n"})
	var wg sync.WaitGroup
	errs := make(chan string, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodPost, "/api/run", strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			var res RunResponse
			if rec.Code != http.StatusOK {
				errs <- "status " + rec.Result().Status
				return
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				errs <- err.Error()
				return
			}
			if !res.OK || res.Output != "42\n" {
				errs <- res.Error
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("concurrent run failed: %q", e)
	}
}
