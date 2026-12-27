package provider

import (
	"encoding/json"
	"testing"
)

func TestJSONFromTheAPIIsWrittenAsJsonencodeWritesIt(t *testing.T) {
	for from, want := range map[string]string{
		`{"op":"in","field":"plan","values":["pro"]}`: `{"field":"plan","op":"in","values":["pro"]}`,
		`[{"b":{"d":1,"c":2},"a":null}]`:              `[{"a":null,"b":{"c":2,"d":1}}]`,
		`{ "seats": 9007199254740993 }`:               `{"seats":9007199254740993}`,
		`[12345678901234567890123, 0.1, 1e3, -2.50]`:  `[12345678901234567890123,0.1,1000,-2.5]`,
		`"<a> & b"`: `"\u003ca\u003e \u0026 b"`,
		`true`:      `true`,
	} {
		if got := jsonValue(json.RawMessage(from)).ValueString(); got != want {
			t.Errorf("%s is written %s, not %s", from, got, want)
		}
	}
}
