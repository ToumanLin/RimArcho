package app

import "testing"

// Without a record the questions are answered without any list state, so they cannot load
// or synchronize one: there is none to read here, not even an environment.
func TestResetQuestionsNeedNoListWithoutARecord(t *testing.T) {
	t.Parallel()
	a, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if qs, err := a.ResetQuestions(nil); err != nil || len(qs) != 0 {
		t.Fatalf("%v, %v", qs, err)
	}
	if a.stCache != nil || a.ixCache != nil {
		t.Fatal("a list or an index was read")
	}
	// an answered or deleted question leaves no value, or an empty one
	for value, want := range map[string]bool{"": false, "[]": true} {
		if err := a.Store.SetMeta("external-reset:7", value); err != nil {
			t.Fatal(err)
		}
		if has, err := a.Store.HasResets(); err != nil || has != want {
			t.Errorf("value %q: %v, %v", value, has, err)
		}
	}
	if err := a.Store.SetMeta("external-reset:7", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.Store.SetMeta("external-resets", "x"); err != nil {
		t.Fatal(err)
	}
	if has, err := a.Store.HasResets(); err != nil || has {
		t.Errorf("another key counts: %v, %v", has, err)
	}
}
