package config

import (
	"fmt"
	"regexp"
	"strings"
)

// secretLine finds passwords and keys in TOML files and in the my.ini of MySQL.
var secretLine = regexp.MustCompile(`(?i)^(\s*#?\s*[a-z0-9_.-]*(?:password|passwd|secret|secret_key)\s*=\s*)(.*?)(\s*)$`)

const hidden = `"******"`

func secretOf(line string) (start, value string) {
	match := secretLine.FindStringSubmatch(line)
	if match == nil || match[2] == "" || match[2] == `""` || match[2] == "''" {
		return "", ""
	}
	return match[1], match[2]
}

// line is one line of a comparison: kept, removed or added.
type line struct {
	sign byte
	text string
}

// contextLines are shown before and after each change.
const contextLines = 3

// Diff compares two texts in the way of "git diff". Secrets are hidden, but a
// changed one is marked. Without a difference the result is empty.
func Diff(oldName, newName string, before, after []byte) string {
	split := func(content []byte) []string {
		text := strings.TrimSuffix(strings.ReplaceAll(strings.TrimPrefix(string(content), "\ufeff"), "\r\n", "\n"), "\n")
		if text == "" {
			return nil
		}
		return strings.Split(text, "\n")
	}
	lines := compare(split(before), split(after))
	var b strings.Builder
	oldLine, newLine := 1, 1
	for i := 0; i < len(lines); {
		if lines[i].sign == ' ' {
			oldLine, newLine, i = oldLine+1, newLine+1, i+1
			continue
		}
		// A block starts some lines earlier and ends once enough lines are equal.
		start, end, same := max(0, i-contextLines), i, 0
		for end < len(lines) && same <= 2*contextLines {
			if lines[end].sign == ' ' {
				same++
			} else {
				same = 0
			}
			end++
		}
		end -= max(0, same-contextLines)
		if b.Len() == 0 {
			fmt.Fprintf(&b, "--- %s\n+++ %s\n", oldName, newName)
		}
		oldStart, newStart := oldLine-(i-start), newLine-(i-start)
		var body strings.Builder
		oldCount, newCount := 0, 0
		for _, l := range lines[start:end] {
			if l.sign != '+' {
				oldCount++
			}
			if l.sign != '-' {
				newCount++
			}
			body.WriteString(string(l.sign) + mask(l) + "\n")
		}
		if oldCount == 0 {
			oldStart--
		}
		if newCount == 0 {
			newStart--
		}
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n%s", oldStart, oldCount, newStart, newCount, body.String())
		oldLine, newLine, i = oldStart+oldCount, newStart+newCount, end
		if oldCount == 0 {
			oldLine++
		}
	}
	return b.String()
}

func mask(l line) string {
	start, value := secretOf(l.text)
	if value == "" {
		return l.text
	}
	if l.sign == '+' {
		return start + `"****** (changed)"`
	}
	return start + hidden
}

// compare finds the longest common sequence of lines. The files are short, so
// the simple method with a table is fast enough.
func compare(before, after []string) (lines []line) {
	common := make([][]int, len(before)+1)
	for i := range common {
		common[i] = make([]int, len(after)+1)
	}
	for i := len(before) - 1; i >= 0; i-- {
		for j := len(after) - 1; j >= 0; j-- {
			if before[i] == after[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(before) || j < len(after) {
		switch {
		case i < len(before) && j < len(after) && before[i] == after[j]:
			lines = append(lines, line{' ', before[i]})
			i, j = i+1, j+1
		case j >= len(after) || i < len(before) && common[i+1][j] >= common[i][j+1]:
			lines = append(lines, line{'-', before[i]})
			i++
		default:
			lines = append(lines, line{'+', after[j]})
			j++
		}
	}
	return lines
}
