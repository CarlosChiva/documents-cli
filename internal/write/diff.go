package write

import (
	"fmt"
	"strings"
)

// UnifiedDiff renders a unified diff (3 lines of context) of
// oldContent against newContent for display path. It returns ""
// when the contents are identical.
func UnifiedDiff(display string, oldContent, newContent []byte) string {
	oldLines := splitDiffLines(string(oldContent))
	newLines := splitDiffLines(string(newContent))
	if equalStrings(oldLines, newLines) {
		return ""
	}
	ops := editScript(oldLines, newLines)
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n", display)
	fmt.Fprintf(&b, "+++ b/%s\n", display)
	for _, hunk := range groupHunks(ops, 3) {
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", hunk.oldStart, hunk.oldCount, hunk.newStart, hunk.newCount)
		for _, op := range hunk.ops {
			switch op.kind {
			case opEqual:
				fmt.Fprintf(&b, " %s\n", op.text)
			case opDelete:
				fmt.Fprintf(&b, "-%s\n", op.text)
			case opInsert:
				fmt.Fprintf(&b, "+%s\n", op.text)
			}
		}
	}
	return b.String()
}

func splitDiffLines(content string) []string {
	if content == "" {
		return nil
	}
	lines := strings.Split(content, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type opKind int

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

type diffOp struct {
	kind opKind
	text string
}

// editScript computes a line edit script via longest common
// subsequence. Files handled by doc are small enough for the
// O(n*m) table.
func editScript(oldLines, newLines []string) []diffOp {
	n, m := len(oldLines), len(newLines)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var ops []diffOp
	i, j := 0, 0
	for i < n && j < m {
		if oldLines[i] == newLines[j] {
			ops = append(ops, diffOp{opEqual, oldLines[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, diffOp{opDelete, oldLines[i]})
			i++
		} else {
			ops = append(ops, diffOp{opInsert, newLines[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, diffOp{opDelete, oldLines[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, diffOp{opInsert, newLines[j]})
	}
	return ops
}

type hunk struct {
	ops      []diffOp
	oldStart int
	oldCount int
	newStart int
	newCount int
}

// groupHunks splits ops into hunks, keeping up to context equal
// lines around each change and merging changes separated by at
// most 2*context equal lines.
func groupHunks(ops []diffOp, context int) []hunk {
	var changes []int
	for i, op := range ops {
		if op.kind != opEqual {
			changes = append(changes, i)
		}
	}
	if len(changes) == 0 {
		return nil
	}
	var hunks []hunk
	hunkStart := max(0, changes[0]-context)
	lastChange := changes[0]
	for _, idx := range changes[1:] {
		if idx-lastChange-1 > 2*context {
			end := min(len(ops), lastChange+context+1)
			hunks = append(hunks, makeHunk(ops, hunkStart, end))
			hunkStart = max(0, idx-context)
		}
		lastChange = idx
	}
	hunks = append(hunks, makeHunk(ops, hunkStart, min(len(ops), lastChange+context+1)))
	return hunks
}

func makeHunk(ops []diffOp, start, end int) hunk {
	h := hunk{ops: ops[start:end]}
	// Count lines before the hunk in each file to set 1-based
	// starts (for a zero-count hunk, start is the preceding line).
	var oldBefore, newBefore int
	for _, op := range ops[:start] {
		switch op.kind {
		case opEqual:
			oldBefore++
			newBefore++
		case opDelete:
			oldBefore++
		case opInsert:
			newBefore++
		}
	}
	for _, op := range h.ops {
		switch op.kind {
		case opEqual:
			h.oldCount++
			h.newCount++
		case opDelete:
			h.oldCount++
		case opInsert:
			h.newCount++
		}
	}
	if h.oldCount > 0 {
		h.oldStart = oldBefore + 1
	} else {
		h.oldStart = oldBefore
	}
	if h.newCount > 0 {
		h.newStart = newBefore + 1
	} else {
		h.newStart = newBefore
	}
	return h
}
