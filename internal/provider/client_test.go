package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func serve(t *testing.T, status int, body string) *Client {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer cfp_test" {
			t.Errorf("token not sent: %q", r.Header.Get("Authorization"))
		}
		if r.URL.Path != "/api/v1/tenant-levels/company/tenants/acme%2Fone" && r.URL.RawPath != "/api/v1/tenant-levels/company/tenants/acme%2Fone" {
			t.Errorf("path %q", r.URL.RawPath)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return NewClient(s.URL+"/", "cfp_test", "test")
}

var tenantPath = PathOf("tenant-levels", "company", "tenants", "acme/one")

func TestAnswerIsDecoded(t *testing.T) {
	var e tenantJSON
	if err := serve(t, 200, `{"key":"acme","name":"Acme Corp","parent":null}`).Do(context.Background(), "GET", tenantPath, nil, &e); err != nil {
		t.Fatal(err)
	}
	if e.Name != "Acme Corp" || e.Parent != nil {
		t.Fatalf("%+v", e)
	}
}

func TestRefusalIsTheAPIsError(t *testing.T) {
	err := serve(t, 404, `{"error":"no company “acme”","code":"not_found"}`).Do(context.Background(), "GET", tenantPath, nil, nil)
	var e *APIError
	if !errors.As(err, &e) || e.Code != "not_found" || !IsNotFound(err) {
		t.Fatalf("%v", err)
	}
}

func TestAChangeForReviewIsPending(t *testing.T) {
	for _, body := range []string{`{"applied":false,"request":17}`, `{"archived":false,"requests":[17]}`} {
		err := serve(t, 202, body).Do(context.Background(), "PUT", tenantPath, map[string]any{"name": "Acme"}, nil)
		var p *PendingError
		if !errors.As(err, &p) || len(p.Requests) != 1 || p.Requests[0] != 17 {
			t.Fatalf("%s: %v", body, err)
		}
	}
}
