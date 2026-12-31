package server

import "testing"

func TestHasPathTraversal_ColonEdgeCases(t *testing.T) {
	cases := []struct {
		input string
		want  bool
	}{
		{"../../foo:bar", true},
		{"../a:b/c", true},
		{"dir/a:b/../c", true},
		{"remote:../secret", true},
		{"remote:..", true},
		{`C:\Users\..\secret`, true},
		{"remote:a/b:c/d", false},
		{"dir/file:1.txt", false},
		{"safe/path/file.txt", false},
	}
	for _, tc := range cases {
		if got := hasPathTraversal(tc.input); got != tc.want {
			t.Errorf("hasPathTraversal(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}
