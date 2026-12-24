package tui

import "strings"

type diffLine struct {
	// sign is + for an added line, - for one taken out, and a space for one that stays.
	sign byte
	text string
}

// diffLimit bounds the table comparing two texts, past which the whole middle shows as replaced.
const diffLimit = 4_000_000

// diffContext is how many unchanged lines show around a change.
const diffContext = 2

// diffLines compares two texts line by line, keeping a few unchanged lines around each change. A
// zero sign stands where lines were left out.
func diffLines(before, after string) (lines []diffLine, added, removed int) {
	a, b := splitLines(before), splitLines(after)
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	var all []diffLine
	for _, line := range a[:start] {
		all = append(all, diffLine{' ', line})
	}
	all = append(all, middle(a[start:len(a)-end], b[start:len(b)-end])...)
	for _, line := range a[len(a)-end:] {
		all = append(all, diffLine{' ', line})
	}

	near := make([]bool, len(all))
	for i, line := range all {
		switch line.sign {
		case '+':
			added++
		case '-':
			removed++
		default:
			continue
		}
		for j := max(i-diffContext, 0); j <= min(i+diffContext, len(all)-1); j++ {
			near[j] = true
		}
	}
	for i, line := range all {
		switch {
		case near[i]:
			lines = append(lines, line)
		case len(lines) > 0 && lines[len(lines)-1].sign != 0:
			lines = append(lines, diffLine{})
		}
	}
	if n := len(lines); n > 0 && lines[n-1].sign == 0 {
		lines = lines[:n-1]
	}
	return lines, added, removed
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// middle compares lines by their longest common subsequence.
func middle(a, b []string) []diffLine {
	var out []diffLine
	if len(a)*len(b) > diffLimit {
		for _, line := range a {
			out = append(out, diffLine{'-', line})
		}
		for _, line := range b {
			out = append(out, diffLine{'+', line})
		}
		return out
	}
	common := make([][]int, len(a)+1)
	for i := range common {
		common[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			out = append(out, diffLine{' ', a[i]})
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && common[i+1][j] >= common[i][j+1]:
			out = append(out, diffLine{'-', a[i]})
			i++
		default:
			out = append(out, diffLine{'+', b[j]})
			j++
		}
	}
	return out
}
