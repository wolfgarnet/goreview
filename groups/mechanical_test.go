package groups

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/diff"
	"github.com/wolfgarnet/goreview/review"
)

func TestMechanical(t *testing.T) {
	// Each file's one change is a case; moved.go's lines come from
	// gone.go.
	const mechanicalDiff = `diff --git a/space.go b/space.go
--- a/space.go
+++ b/space.go
@@ -1,2 +1,3 @@
 package a
-func f(a int, b int) { return }
+func f(a int,
+	b int) { return }
diff --git a/rename.go b/rename.go
--- a/rename.go
+++ b/rename.go
@@ -1,3 +1,3 @@
 package a
-var count = total(count)
-func total(count int) int { return count }
+var amount = total(amount)
+func total(amount int) int { return amount }
diff --git a/two.go b/two.go
--- a/two.go
+++ b/two.go
@@ -1,2 +1,2 @@
 package a
-var count = total(count)
+var amount = sum(amount)
diff --git a/value.go b/value.go
--- a/value.go
+++ b/value.go
@@ -1,2 +1,2 @@
 package a
-var limit = 10
+var limit = 20
diff --git a/gone.go b/gone.go
--- a/gone.go
+++ b/gone.go
@@ -1,4 +1,1 @@
 package a
-func moved() {
-	work()
-}
diff --git a/moved.go b/moved.go
--- a/moved.go
+++ b/moved.go
@@ -1,1 +1,5 @@
 package a
+func moved() {
+	work()
+
+}
diff --git a/new.go b/new.go
--- a/new.go
+++ b/new.go
@@ -1,1 +1,2 @@
 package a
+func moved() { extra() }
`
	files, err := diff.Parse(strings.NewReader(mechanicalDiff))
	require.NoError(t, err)
	reviewed := review.New(files)
	mechanics := NewMechanics(reviewed)
	want := map[string]bool{
		"space.go":  true,
		"rename.go": true,
		"two.go":    false, // two names changed
		"value.go":  false,
		"gone.go":   true, // its lines are added in moved.go
		"moved.go":  true,
		"new.go":    false,
	}
	for _, file := range reviewed.Files {
		t.Run(file.Diff.Path(), func(t *testing.T) {
			require.Len(t, file.Changes, 1)
			assert.Equal(t, want[file.Diff.Path()], mechanics.Mechanical(Change{File: file, Index: 0}))
		})
	}
}
