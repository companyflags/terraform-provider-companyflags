package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSwitchesAreOnlyWhatDiffers(t *testing.T) {
	envs, on := switches([]string{"dev", "staging"}, []string{"prod", "dev"})
	if !reflect.DeepEqual(envs, []string{"prod", "staging"}) || !reflect.DeepEqual(on, map[string]bool{"prod": true, "staging": false}) {
		t.Fatalf("%v %v", envs, on)
	}
}

func TestARelationIsSwitchedWhereItCanBeAndTheRestIsPending(t *testing.T) {
	asked := map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked[r.Method+" "+r.URL.Path] = string(body)
		if r.URL.Path == "/api/v1/projects/web/relations/12/environments/prod" {
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"applied":false,"request":17}`))
			return
		}
		_, _ = w.Write([]byte(`{"applied":true}`))
	}))
	t.Cleanup(s.Close)
	r := &relation{base{client: NewClient(s.URL, "cfp_test", "test")}}
	m := relationModel{Project: types.StringValue("web"), ID: types.StringValue("12"), Reason: types.StringValue("Payments first")}
	err := r.turn(context.Background(), m, nil, []string{"prod", "dev", "staging"})
	var p *PendingError
	if !errors.As(err, &p) || !reflect.DeepEqual(p.Requests, []int64{17}) {
		t.Fatalf("%v", err)
	}
	if len(asked) != 3 || asked["PUT /api/v1/projects/web/relations/12/environments/staging"] != `{"on":true,"reason":"Payments first"}` {
		t.Fatalf("%v", asked)
	}
}
