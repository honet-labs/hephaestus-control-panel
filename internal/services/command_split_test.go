package services

import (
	"reflect"
	"testing"
)

func TestSplitCommand(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"   ", nil},
		{"nginx", []string{"nginx"}},
		{`nginx -g "daemon off;"`, []string{"nginx", "-g", "daemon off;"}},
		{`nginx -g 'daemon off;'`, []string{"nginx", "-g", "daemon off;"}},
		{`sh -c "sleep 5 && echo ok"`, []string{"sh", "-c", "sleep 5 && echo ok"}},
		{`java -Dfoo="bar baz" -jar app.jar`, []string{"java", "-Dfoo=bar baz", "-jar", "app.jar"}},
		{`echo "it's" 'a "b"'`, []string{"echo", "it's", `a "b"`}},
		{`printf a\ b`, []string{"printf", "a b"}},
		{`echo ""`, []string{"echo", ""}},
		{`  a	b  `, []string{"a", "b"}},
	}
	for _, tc := range cases {
		got, err := SplitCommand(tc.in)
		if err != nil {
			t.Fatalf("%q: unexpected error: %v", tc.in, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: got %#v want %#v", tc.in, got, tc.want)
		}
	}
	if _, err := SplitCommand(`nginx -g "daemon off;`); err == nil {
		t.Error("expected unterminated quote error")
	}
}
