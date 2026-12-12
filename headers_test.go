package webdav_test

import (
	"mime"
	"net/http"
	"testing"
)

// wantSafeHeaders asserts the stored-XSS defences (audit WD-1) on a response.
func wantSafeHeaders(t *testing.T, what string, h http.Header) {
	t.Helper()
	if got := h.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("%s: X-Content-Type-Options = %q, want nosniff", what, got)
	}
	if got := h.Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
		t.Errorf("%s: Content-Security-Policy = %q", what, got)
	}
}

func wantAttachment(t *testing.T, what string, h http.Header, name string) {
	t.Helper()
	typ, params, err := mime.ParseMediaType(h.Get("Content-Disposition"))
	if err != nil || typ != "attachment" || params["filename"] != name {
		t.Errorf("%s: Content-Disposition = %q (%v), want attachment with filename %q",
			what, h.Get("Content-Disposition"), err, name)
	}
}

// An .html or .svg from the image must never render in the server's origin.
func TestGetAndHeadServeFilesAsSafeAttachments(t *testing.T) {
	fs := newMemFS().
		file("/x.html", "<script>alert(1)</script>").
		file("/x.svg", "<svg onload=alert(1)/>").
		file("/héllo \"q\".txt", "t").
		file("/nosuffix", "<html><script>alert(1)</script>")
	c, _ := serve(t, fs)
	for _, tc := range []struct{ path, name string }{
		{"/x.html", "x.html"},
		{"/x.svg", "x.svg"},
		{"/h%C3%A9llo%20%22q%22.txt", "héllo \"q\".txt"},
		{"/nosuffix", "nosuffix"},
	} {
		for _, m := range []string{"GET", "HEAD"} {
			r := c.do(m, tc.path, "").wantCode(t, http.StatusOK, m+" "+tc.path)
			wantSafeHeaders(t, m+" "+tc.path, r.header)
			wantAttachment(t, m+" "+tc.path, r.header, tc.name)
		}
	}
}

// Range and conditional answers are responses too.
func TestRangeAndNotModifiedKeepTheHeaders(t *testing.T) {
	c, _ := serve(t, newMemFS().file("/x.html", "0123456789"))
	first := c.do("GET", "/x.html", "").wantCode(t, http.StatusOK, "GET")
	r := c.do("GET", "/x.html", "", "Range", "bytes=0-3").wantCode(t, http.StatusPartialContent, "range")
	wantSafeHeaders(t, "206", r.header)
	wantAttachment(t, "206", r.header, "x.html")
	r = c.do("GET", "/x.html", "", "If-None-Match", first.header.Get("ETag")).wantCode(t, http.StatusNotModified, "304")
	wantSafeHeaders(t, "304", r.header)
}

// The sendfile path (a HostFile) goes through the same ServeContent call.
func TestHostFileKeepsTheSafeHeaders(t *testing.T) {
	fs := newHostFS(t, []byte("<script>alert(1)</script>"))
	d, _ := serve(t, fs)
	for _, m := range []string{"GET", "HEAD"} {
		r := d.do(m, "/big.bin", "").wantCode(t, http.StatusOK, m)
		wantSafeHeaders(t, m+" hostfile", r.header)
		wantAttachment(t, m+" hostfile", r.header, "big.bin")
	}
}

// The generated listing and the error bodies carry the headers too.
func TestListingAndErrorsCarrySafeHeaders(t *testing.T) {
	c, _ := serve(t, newMemFS().dir("/d").file("/d/a.html", "x"))
	for _, m := range []string{"GET", "HEAD"} {
		r := c.do(m, "/d/", "").wantCode(t, http.StatusOK, m+" listing")
		wantSafeHeaders(t, m+" listing", r.header)
		r = c.do(m, "/missing", "").wantCode(t, http.StatusNotFound, m+" 404")
		wantSafeHeaders(t, m+" 404", r.header)
	}
	r := c.do("BREW", "/d/", "").wantCode(t, http.StatusMethodNotAllowed, "405")
	wantSafeHeaders(t, "405", r.header)
}
