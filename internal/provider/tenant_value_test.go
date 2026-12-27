package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var seats = tenantValueModel{Project: types.StringValue("web"), Environment: types.StringValue("prod"), Flag: types.StringValue("seats"),
	Tenant: types.StringValue("acme"), Value: jsontypes.NewNormalizedValue("500"), Reason: types.StringValue("Contract 1204")}

func valueServer(t *testing.T, stored string, sent *string) *tenantValue {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/projects/web/environments/prod/flags/seats/tenants/acme" {
			t.Errorf("path %q", r.URL.Path)
		}
		if r.Method == "PUT" {
			body, _ := io.ReadAll(r.Body)
			*sent = string(body)
			_, _ = w.Write([]byte(`{"applied":true}`))
			return
		}
		_, _ = w.Write([]byte(stored))
	}))
	t.Cleanup(s.Close)
	return &tenantValue{base{client: NewClient(s.URL, "cfp_test", "test")}}
}

func TestATenantsValueIsSentAsItself(t *testing.T) {
	var sent string
	now, err := valueServer(t, `{"value":500,"rules":false}`, &sent).put(context.Background(), seats)
	if err != nil || now.Value.ValueString() != "500" {
		t.Fatalf("%v %v", now, err)
	}
	if sent != `{"reason":"Contract 1204","value":500}` {
		t.Fatalf("sent %s", sent)
	}
}

func TestATenantWithRulesAloneHasNoValue(t *testing.T) {
	if _, err := valueServer(t, `{"value":null,"rules":true}`, nil).read(context.Background(), seats); !IsNotFound(err) {
		t.Fatalf("%v", err)
	}
}
