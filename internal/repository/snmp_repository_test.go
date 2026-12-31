package repository

import (
	"reflect"
	"testing"
)

func TestOidAncestors(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want []string
	}{
		{"nested oid", "1.3.6.1.4.1.9.1", []string{"1", "1.3", "1.3.6", "1.3.6.1", "1.3.6.1.4", "1.3.6.1.4.1", "1.3.6.1.4.1.9", "1.3.6.1.4.1.9.1"}},
		{"leading and trailing dots", ".1.3.6.", []string{"1", "1.3", "1.3.6"}},
		{"single arc", "1", []string{"1"}},
		{"empty", "  ", nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := oidAncestors(tc.in); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("oidAncestors(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}
