package bot

import (
	"reflect"
	"testing"
)

func TestEventBody(t *testing.T) {
	for _, raw := range []string{"null", "[1]", "{"} {
		if _, err := eventBody(7, []byte(raw)); err == nil {
			t.Errorf("expected a failure for %s", raw)
		}
	}
	body, err := eventBody(7, []byte(`{"content":"receipt","allowed_mentions":{"parse":["everyone"]}}`))
	if err != nil || body["content"] != "receipt" || body["nonce"] != "7" || body["enforce_nonce"] != true ||
		!reflect.DeepEqual(body["allowed_mentions"], map[string]any{"parse": []string{}}) {
		t.Fatalf("unexpected event: %v, %v", body, err)
	}
}
