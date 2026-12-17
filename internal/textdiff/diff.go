package textdiff

import (
	"fmt"
	"strings"
)

const context = 3

type op struct {
	kind byte
	line string
}

// Unified returns the hunks of a unified diff between two texts, without file
// headers, or "" when the texts have the same lines.
func Unified(before, after string) string {
	ops := diff(splitLines(before), splitLines(after))
	var changed []int
	for i, o := range ops {
		if o.kind != ' ' {
			changed = append(changed, i)
		}
	}
	var out strings.Builder
	for i := 0; i < len(changed); {
		j := i
		for j+1 < len(changed) && changed[j+1]-changed[j] <= 2*context {
			j++
		}
		writeHunk(&out, ops, max(0, changed[i]-context), min(len(ops), changed[j]+context+1))
		i = j + 1
	}
	return out.String()
}

func writeHunk(out *strings.Builder, ops []op, from, end int) {
	oldStart, newStart := 1, 1
	for _, o := range ops[:from] {
		if o.kind != '+' {
			oldStart++
		}
		if o.kind != '-' {
			newStart++
		}
	}
	oldCount, newCount := 0, 0
	for _, o := range ops[from:end] {
		if o.kind != '+' {
			oldCount++
		}
		if o.kind != '-' {
			newCount++
		}
	}
	if oldCount == 0 {
		oldStart--
	}
	if newCount == 0 {
		newStart--
	}
	fmt.Fprintf(out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
	for _, o := range ops[from:end] {
		out.WriteByte(o.kind)
		out.WriteString(o.line)
		out.WriteByte('\n')
	}
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// maxTrace bounds the frontier cells kept for backtracking. Beyond it the
// texts share too little for a line diff to help, and every line is replaced.
const maxTrace = 1 << 22

// diff is Myers' O(ND) algorithm. Each step keeps only the frontier it can
// reach, so memory grows with the square of the edit distance.
func diff(a, b []string) []op {
	n, m := len(a), len(b)
	offset := n + m + 1
	v := make([]int, 2*offset+1)
	var trace [][]int
	kept := 0
	for d := 0; d <= n+m; d++ {
		kept += 2*d + 1
		if kept > maxTrace {
			return replaceAll(a, b)
		}
		trace = append(trace, append([]int(nil), v[offset-d:offset+d+1]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				return backtrack(trace, a, b)
			}
		}
	}
	return nil
}

func replaceAll(a, b []string) []op {
	ops := make([]op, 0, len(a)+len(b))
	for _, line := range a {
		ops = append(ops, op{'-', line})
	}
	for _, line := range b {
		ops = append(ops, op{'+', line})
	}
	return ops
}

// backtrack reads trace[d], which holds diagonals -d..d of the frontier left
// by step d-1.
func backtrack(trace [][]int, a, b []string) []op {
	x, y := len(a), len(b)
	var ops []op
	for d := len(trace) - 1; d > 0; d-- {
		v := trace[d]
		at := func(k int) int { return v[k+d] }
		k := x - y
		var prevK int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := at(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			ops = append(ops, op{' ', a[x]})
		}
		if x == prevX {
			y--
			ops = append(ops, op{'+', b[y]})
		} else {
			x--
			ops = append(ops, op{'-', a[x]})
		}
	}
	for x > 0 {
		x--
		ops = append(ops, op{' ', a[x]})
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	return ops
}
