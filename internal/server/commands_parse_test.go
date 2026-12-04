//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestSplitCommandTokens(t *testing.T) {
	cases := []struct {
		line string
		want []string
		err  bool
	}{
		{`/say hello world`, []string{"say", "hello", "world"}, false},
		{`/say "hello world"`, []string{"say", "hello world"}, false},
		{`/say 'a  b' c`, []string{"say", "a  b", "c"}, false},
		{`/say "a\"b"`, []string{"say", `a"b`}, false},
		{`/say ""`, []string{"say", ""}, false},
		{`/say "unterminated`, nil, true},
		{`/say trailing\`, nil, true},
	}
	for _, tc := range cases {
		got, err := splitCommandTokens(tc.line)
		if (err != nil) != tc.err {
			t.Fatalf("%q: err=%v wantErr=%v", tc.line, err, tc.err)
		}
		if tc.err {
			continue
		}
		if len(got) != len(tc.want) {
			t.Fatalf("%q: tokens=%v want=%v", tc.line, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%q: token[%d]=%q want=%q", tc.line, i, got[i], tc.want[i])
			}
		}
	}
}
