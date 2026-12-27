package supervisor

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBaseURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer geheim" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/network/info":
			fmt.Fprint(w, `{"result":"ok","data":{"interfaces":[{"primary":false,"ipv4":{"address":["10.0.0.1/24"]}},{"primary":true,"ipv4":{"address":["192.168.178.20/24"]}}]}}`)
		case "/addons/self/info":
			fmt.Fprint(w, `{"result":"ok","data":{"network":{"8090/tcp":8095}}}`)
		}
	}))
	defer srv.Close()
	c := New("geheim")
	c.Base = srv.URL
	if got := c.BaseURL(); got != "http://192.168.178.20:8095" {
		t.Fatal(got)
	}
	c.Token = "falsch"
	if got := c.BaseURL(); got != "" {
		t.Fatal(got)
	}
}
