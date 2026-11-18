package git

import "testing"

func TestParseDiff(t *testing.T) {
	out := `diff --git a/x.go b/x.go
index 1111111..2222222 100644
--- a/x.go
+++ b/x.go
@@ -1,4 +1,4 @@ func foo
 a
-b
+B
+--flag
 c
\ No newline at end of file
`
	d := ParseDiff(out)
	want := []Line{
		{Context, 1, 1, "a"},
		{Removed, 2, 0, "b"},
		{Added, 0, 2, "B"},
		{Added, 0, 3, "--flag"},
		{Context, 3, 4, "c"},
	}
	if len(d.Lines) != len(want) {
		t.Fatalf("got %d lines: %+v", len(d.Lines), d.Lines)
	}
	for i, w := range want {
		if d.Lines[i] != w {
			t.Errorf("line %d: got %+v want %+v", i, d.Lines[i], w)
		}
	}
}

func TestParseBinaryAndMode(t *testing.T) {
	if !ParseDiff("diff --git a/b b/b\nBinary files a/b and b/b differ\n").Binary {
		t.Error("expected binary")
	}
	d := ParseDiff("diff --git a/s b/s\nold mode 100644\nnew mode 100755\n")
	if d.Note == "" || len(d.Lines) != 0 {
		t.Errorf("expected mode note, got %+v", d)
	}
}
