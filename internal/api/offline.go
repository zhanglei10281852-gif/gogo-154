package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
)

// Result is what a handler answered.
type Result struct {
	Status int
	Body   string
}

// recorder collects what a handler writes, so a request can be served without a
// listener. A fare service is awkward to poke at over a socket during a release
// check: the interesting requests have to arrive in order, and the answer to one
// decides the next.
type recorder struct {
	status int
	header http.Header
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header {
	if r.header == nil {
		r.header = make(http.Header)
	}
	return r.header
}

func (r *recorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(p)
}

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

// Call serves one request against a handler in this process and hands back what
// the handler wrote.
func Call(handler http.Handler, method, path, body string) (Result, error) {
	if !strings.HasPrefix(path, "/") {
		return Result{}, fmt.Errorf("a path has to start with a slash, got %q", path)
	}
	request, err := http.NewRequest(strings.ToUpper(method), "http://farecut.invalid"+path, strings.NewReader(body))
	if err != nil {
		return Result{}, fmt.Errorf("%s %s: %v", method, path, err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	held := &recorder{}
	handler.ServeHTTP(held, request)
	if held.status == 0 {
		held.status = http.StatusOK
	}
	return Result{Status: held.status, Body: held.body.String()}, nil
}
