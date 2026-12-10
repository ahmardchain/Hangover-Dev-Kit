package casebook

import (
	"reflect"
	"testing"
)

func TestCandidates(t *testing.T) {
	got := candidates("whyfail|gno.land/r/x/demo|Tip|bad_amount")
	want := []string{"whyfail|gno.land/r/x/demo|Tip|bad_amount", "whyfail|gno.land/r/x/demo|Tip"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("whyfail candidates = %q", got)
	}
	got = candidates("panic|gno.land/r/x/c|c: Inc: step must be positive, got N")
	want = []string{"panic|gno.land/r/x/c|c: Inc: step must be positive, got N", "panic|gno.land/r/x/c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("panic candidates = %q", got)
	}
}

func TestUnquoteEval(t *testing.T) {
	// The shape vm/qeval returned on the local node for Lookup(...).
	s, err := UnquoteEval(`("{\"id\":2,\"votes\":0}" string)`)
	if err != nil || s != `{"id":2,"votes":0}` {
		t.Errorf("UnquoteEval = %q, %v", s, err)
	}
	if _, err := UnquoteEval(`(1 int)`); err == nil {
		t.Error("non-string accepted")
	}
}
