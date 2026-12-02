package static

import (
	"compress/gzip"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func gz(t *testing.T, s string) []byte {
	t.Helper()
	var b strings.Builder
	w := gzip.NewWriter(&b)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return []byte(b.String())
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "dist")
	files := map[string][]byte{
		"index.html":                                  []byte("<html>x</html>"),
		"index.html.gz":                               gz(t, "<html>x</html>"),
		"index-AbCd1234.js":                           []byte("console.log(1)"),
		"index-AbCd1234.js.gz":                        gz(t, "console.log(1)"),
		"favicon.svg":                                 []byte("<svg/>"),
		"plain.txt":                                   []byte("plain"),
		"csp.json":                                    []byte(`{"scriptHashes":[]}`),
		".env":                                        []byte("SECRET=1"),
		"sub/inner.txt":                               []byte("inner"),
		filepath.Join("..", "go.mod"):                 []byte("module x"),
		"app/version.json":                            []byte(`{"version":"1"}`),
		"app/manifest.js":                             []byte("x"),
		"app/immutable/chunks/-NZQC4Ay.js":            []byte("chunk"),
		"app/immutable/chunks/-NZQC4Ay.js.gz":         gz(t, "chunk"),
		"app/immutable/nodes/0.CWE2rGxL.js":           []byte("node"),
		"app/immutable/entry/start.WokmDwzp.js":       []byte("start"),
		"app/immutable/assets/0.CnOcraGj.css":         []byte("css"),
		"app/immutable/chunks/short.js":               []byte("not hashed"),
		"app/immutable/chunks/.AbCd1234.js":           []byte("hidden"),
		"app/immutable/other/AbCd1234.js":             []byte("unknown folder"),
		"app/immutable/AbCd1234.js":                   []byte("no folder"),
		filepath.Join("..", "outside", "AbCd1234.js"): []byte("outside"),
	}
	for n, c := range files {
		p := filepath.Join(dir, n)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, c, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "go.mod"), filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHandler(t *testing.T) {
	dir := fixture(t)
	csp := CSP([]string{"sha256-abc"})
	h := Handler(dir, csp)
	const gzipEnc = "gzip, deflate"
	tests := []struct {
		name, method, path, ae string
		status                 int
		ctype, cache, encoding string
		code                   string
	}{
		{"root", "GET", "/", "", 200, "text/html; charset=utf-8", "no-store", "", ""},
		{"root gzip", "GET", "/", gzipEnc, 200, "text/html; charset=utf-8", "no-store", "gzip", ""},
		{"index.html", "GET", "/index.html", "", 200, "text/html; charset=utf-8", "no-store", "", ""},
		{"top-level asset", "GET", "/index-AbCd1234.js", "", 200, "text/javascript; charset=utf-8", "no-cache", "", ""},
		{"top-level asset gzip", "GET", "/index-AbCd1234.js", gzipEnc, 200, "text/javascript; charset=utf-8", "no-cache", "gzip", ""},
		{"plain no gz file", "GET", "/plain.txt", gzipEnc, 200, "text/plain; charset=utf-8", "no-cache", "", ""},
		{"svg", "GET", "/favicon.svg", "", 200, "image/svg+xml", "no-cache", "", ""},
		{"HEAD", "HEAD", "/app/immutable/chunks/-NZQC4Ay.js", gzipEnc, 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", "gzip", ""},
		{"POST", "POST", "/", "", 405, "application/json", "", "", "method_not_allowed"},
		{"encoded dotdot", "GET", "/%2e%2e/go.mod", "", 404, "application/json", "", "", "not_found"},
		{"dotdot", "GET", "/../go.mod", "", 404, "application/json", "", "", "not_found"},
		{"dotfile", "GET", "/.env", "", 404, "application/json", "", "", "not_found"},
		{"two segments", "GET", "/a/b", "", 404, "application/json", "", "", "not_found"},
		{"nested real file", "GET", "/sub/inner.txt", "", 404, "application/json", "", "", "not_found"},
		{"csp.json", "GET", "/csp.json", "", 404, "application/json", "", "", "not_found"},
		{"gz direct", "GET", "/index.html.gz", "", 404, "application/json", "", "", "not_found"},
		{"symlink outside", "GET", "/link.txt", "", 404, "application/json", "", "", "not_found"},
		{"directory", "GET", "/sub", "", 404, "application/json", "", "", "not_found"},
		{"missing", "GET", "/nope.js", "", 404, "application/json", "", "", "not_found"},
		{"kit chunk", "GET", "/app/immutable/chunks/-NZQC4Ay.js", "", 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", "", ""},
		{"kit chunk gzip", "GET", "/app/immutable/chunks/-NZQC4Ay.js", gzipEnc, 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", "gzip", ""},
		{"kit node", "GET", "/app/immutable/nodes/0.CWE2rGxL.js", "", 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", "", ""},
		{"kit entry", "GET", "/app/immutable/entry/start.WokmDwzp.js", "", 200, "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", "", ""},
		{"kit css", "GET", "/app/immutable/assets/0.CnOcraGj.css", "", 200, "text/css; charset=utf-8", "public, max-age=31536000, immutable", "", ""},
		{"kit version", "GET", "/app/version.json", "", 200, "application/json", "no-cache", "", ""},
		{"kit gz direct", "GET", "/app/immutable/chunks/-NZQC4Ay.js.gz", "", 404, "application/json", "", "", "not_found"},
		{"kit unhashed name", "GET", "/app/immutable/chunks/short.js", "", 404, "application/json", "", "", "not_found"},
		{"kit hidden file", "GET", "/app/immutable/chunks/.AbCd1234.js", "", 404, "application/json", "", "", "not_found"},
		{"kit unknown folder", "GET", "/app/immutable/other/AbCd1234.js", "", 404, "application/json", "", "", "not_found"},
		{"kit no folder", "GET", "/app/immutable/AbCd1234.js", "", 404, "application/json", "", "", "not_found"},
		{"app file not listed", "GET", "/app/manifest.js", "", 404, "application/json", "", "", "not_found"},
		{"kit dotdot", "GET", "/app/immutable/chunks/../../../../outside/AbCd1234.js", "", 404, "application/json", "", "", "not_found"},
		{"kit dotdot segment", "GET", "/app/immutable/../immutable/chunks/-NZQC4Ay.js", "", 404, "application/json", "", "", "not_found"},
		{"kit directory", "GET", "/app/immutable/chunks", "", 404, "application/json", "", "", "not_found"},
		{"app directory", "GET", "/app", "", 404, "application/json", "", "", "not_found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "/", nil)
			r.URL.Path = tc.path // mux hands the decoded path over verbatim
			if tc.ae != "" {
				r.Header.Set("Accept-Encoding", tc.ae)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d (%s)", rec.Code, tc.status, rec.Body)
			}
			hd := rec.Header()
			if got := hd.Get("Content-Type"); got != tc.ctype {
				t.Errorf("Content-Type %q, want %q", got, tc.ctype)
			}
			if tc.cache != "" && hd.Get("Cache-Control") != tc.cache {
				t.Errorf("Cache-Control %q, want %q", hd.Get("Cache-Control"), tc.cache)
			}
			if got := hd.Get("Content-Encoding"); got != tc.encoding {
				t.Errorf("Content-Encoding %q, want %q", got, tc.encoding)
			}
			if tc.encoding == "gzip" && hd.Get("Vary") != "Accept-Encoding" {
				t.Errorf("Vary %q", hd.Get("Vary"))
			}
			if hd.Get("Content-Security-Policy") != csp {
				t.Errorf("CSP %q, want %q", hd.Get("Content-Security-Policy"), csp)
			}
			if hd.Get("X-Content-Type-Options") != "nosniff" || hd.Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("security headers missing: %v", hd)
			}
			if tc.code != "" {
				var body struct{ Error, Code string }
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != tc.code || body.Error == "" {
					t.Errorf("body %q: %+v %v", rec.Body, body, err)
				}
			}
			if tc.method == "HEAD" && rec.Body.Len() != 0 {
				t.Errorf("HEAD body %d bytes", rec.Body.Len())
			}
		})
	}
}

func TestHandlerGzipBodyRoundTrips(t *testing.T) {
	h := Handler(fixture(t), CSP(nil))
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	n, _ := zr.Read(buf)
	if string(buf[:n]) != "<html>x</html>" {
		t.Errorf("body %q", buf[:n])
	}
}

func TestCSP(t *testing.T) {
	want := "default-src 'self'; script-src 'self' 'sha256-a' 'sha256-b'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"
	if got := CSP([]string{"sha256-a", "sha256-b"}); got != want {
		t.Errorf("got %q", got)
	}
	if got := CSP(nil); !strings.Contains(got, "script-src 'self'; style-src") {
		t.Errorf("no hashes: %q", got)
	}
}

func TestLoadHashes(t *testing.T) {
	write := func(content string) string {
		d := t.TempDir()
		if content != "" {
			if err := os.WriteFile(filepath.Join(d, "csp.json"), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	got, err := LoadHashes(write(`{"scriptHashes":["sha256-x"]}`))
	if err != nil || len(got) != 1 || got[0] != "sha256-x" {
		t.Errorf("valid: %v %v", got, err)
	}
	if _, err := LoadHashes(write("")); err == nil {
		t.Error("missing file: want error")
	}
	if _, err := LoadHashes(write("{nope")); err == nil {
		t.Error("invalid JSON: want error")
	}
}

func TestMissing(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		status       int
		code         string
	}{
		{"GET", "/", 503, "ui_missing"},
		{"GET", "/app.js", 404, "not_found"},
		{"POST", "/", 404, "not_found"},
	} {
		r := httptest.NewRequest(tc.method, "/", nil)
		r.URL.Path = tc.path
		rec := httptest.NewRecorder()
		Missing().ServeHTTP(rec, r)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), `"`+tc.code+`"`) {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, rec.Code, rec.Body)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Security-Policy") != CSP(nil) {
			t.Errorf("%s %s: security headers missing: %v", tc.method, tc.path, rec.Header())
		}
	}
}

func TestOpenRegular(t *testing.T) {
	root, err := os.OpenRoot(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close() //nolint:errcheck // test
	if f, _, ok := openRegular(root, "index.html"); !ok {
		t.Fatal("regular file refused")
	} else {
		f.Close() //nolint:errcheck // test
	}
	for _, name := range []string{"link.txt", "missing.js", "sub", "../go.mod"} {
		if _, _, ok := openRegular(root, name); ok {
			t.Errorf("%s: opened", name)
		}
	}
}

// A folder of the allowed tree that is a symlink out of the UI directory serves nothing.
func TestHandlerSymlinkedFolder(t *testing.T) {
	dir := fixture(t)
	chunks := filepath.Join(dir, "app", "immutable", "chunks")
	if err := os.RemoveAll(chunks); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "..", "outside"), chunks); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/app/immutable/chunks/AbCd1234.js", nil)
	rec := httptest.NewRecorder()
	Handler(dir, CSP(nil)).ServeHTTP(rec, r)
	if rec.Code != 404 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
}

// The update worker replaces the UI directory by rename; the handler must serve the new tree.
func TestHandlerFollowsReplacedDir(t *testing.T) {
	dir := fixture(t)
	h := Handler(dir, CSP(nil))
	next := dir + ".next"
	if err := os.MkdirAll(next, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(next, "index.html"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, dir); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || rec.Body.String() != "new" {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
}

// A .gz variant that is not a regular file must not label the 404 as gzip.
func TestGzipVariantNotRegular(t *testing.T) {
	dir := fixture(t)
	if err := os.Mkdir(filepath.Join(dir, "plain.txt.gz"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/plain.txt", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	Handler(dir, CSP(nil)).ServeHTTP(rec, r)
	if rec.Code != 200 || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("%d encoding=%q", rec.Code, rec.Header().Get("Content-Encoding"))
	}
}

func TestFileNameNeedsLeadingSlash(t *testing.T) {
	for _, p := range []string{"", "*", "xapp/version.json", "xindex.html"} {
		if name, ok := fileName(p); ok {
			t.Errorf("fileName(%q) = %q, want refused", p, name)
		}
	}
}
