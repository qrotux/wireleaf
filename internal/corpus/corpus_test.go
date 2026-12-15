package corpus

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestCasesNamesUnique(t *testing.T) {
	if len(Cases) == 0 {
		t.Fatal("Cases is empty")
	}
	seen := map[string]bool{}
	for i, c := range Cases {
		if c.Name == "" || c.Group == "" {
			t.Errorf("case %d: empty Name or Group: %+v", i, c)
		}
		if seen[c.Name] {
			t.Errorf("duplicate name %q", c.Name)
		}
		seen[c.Name] = true
		if i > 0 && Cases[i-1].Name >= c.Name {
			t.Errorf("%q is not after %q: Cases must be sorted by Name", c.Name, Cases[i-1].Name)
		}
	}
}

func TestCasesSamplesMarshal(t *testing.T) {
	for _, c := range Cases {
		if c.T == nil {
			t.Errorf("%s: nil T", c.Name)
			continue
		}
		for i, s := range c.Samples {
			if got := reflect.TypeOf(s); got != c.T {
				t.Errorf("%s sample %d: type %v, want %v", c.Name, i, got, c.T)
			}
			if _, err := json.Marshal(s); err != nil {
				t.Errorf("%s sample %d: %v", c.Name, i, err)
			}
		}
	}
}

func TestCasesHaveNever(t *testing.T) {
	for _, c := range Cases {
		if len(c.Never) == 0 {
			t.Errorf("%s: no Never bytes", c.Name)
		}
		if len(c.Samples) > 0 && len(c.NeverClosed) == 0 {
			t.Errorf("%s: samples but no NeverClosed bytes", c.Name)
		}
		var written [][]byte
		for _, s := range c.Samples {
			b, err := json.Marshal(s)
			if err != nil {
				t.Fatalf("%s: %v", c.Name, err)
			}
			written = append(written, b)
		}
		for _, n := range slices.Concat(c.Never, c.NeverClosed) {
			if !json.Valid([]byte(n)) {
				t.Errorf("%s: %q is not valid JSON", c.Name, n)
			}
			for _, w := range written {
				if bytes.Equal([]byte(n), w) {
					t.Errorf("%s: %q is a marshalled sample", c.Name, n)
				}
			}
		}
		for _, n := range c.NeverClosed {
			var m map[string]json.RawMessage
			if err := json.Unmarshal([]byte(n), &m); err != nil {
				t.Errorf("%s: NeverClosed %q is not an object: %v", c.Name, n, err)
			}
		}
	}
}

func TestCasesRootsWriteObjects(t *testing.T) {
	for _, c := range Cases {
		for i, s := range c.Samples {
			b, _ := json.Marshal(s)
			if len(b) == 0 || b[0] != '{' {
				t.Errorf("%s sample %d: %s is not an object", c.Name, i, b)
			}
		}
	}
}

func TestFind(t *testing.T) {
	c, ok := Find("PStr")
	if !ok || c.Name != "PStr" {
		t.Fatalf("Find(PStr) = %v, %v", c.Name, ok)
	}
	if _, ok := Find("NoSuchShape"); ok {
		t.Fatal("Find(NoSuchShape) found a case")
	}
}
