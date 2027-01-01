// Package sourcetest stands in for the internet, so that tests reach only invented sites.
package sourcetest

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
)

// Sites holds what answers for each host. No other host exists.
type Sites map[string]http.Handler

func (s Sites) RoundTrip(req *http.Request) (res *http.Response, err error) {
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	site, ok := s[req.URL.Host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: req.URL.Host, IsNotFound: true}
	}
	defer func() {
		if recover() == http.ErrAbortHandler {
			res, err = nil, &net.OpError{Op: "read", Err: errors.New("connection reset by peer")}
		}
	}()
	w, asked := httptest.NewRecorder(), req.Clone(req.Context())
	if asked.URL.Path == "" {
		asked.URL.Path = "/"
	}
	site.ServeHTTP(w, asked)
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	res = w.Result()
	res.Request = req
	return res, nil
}

// Page answers every address of a host with the same page.
func Page(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
}
