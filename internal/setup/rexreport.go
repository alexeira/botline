package setup

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	ruleRe    = regexp.MustCompile(`^(\s*)botline \(([^)]*)\)\s*$`)
	flagsRe   = regexp.MustCompile(`^\s*flags: (\d+) kept`)
	zeroRe    = regexp.MustCompile(`(?i)^\s*(errors|warnings): 0\s*$`)
	problemRe = regexp.MustCompile(`(?i)error|warning`)
)

// rexReport is what matters in the output of `rex config check`: the botline
// resume rule, and the lines that report an error or a warning. The report
// lists every built-in rule too, which is noise here.
type rexReport struct {
	// rule is the botline rule and its detail lines; empty when Rex lists none.
	rule []string
	// flagsKept is -1 when the rule has no "flags: N kept" line.
	flagsKept int
	problems  []string
}

func parseRexReport(out string) rexReport {
	r := rexReport{flagsKept: -1}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if m := ruleRe.FindStringSubmatch(line); m != nil && !strings.Contains(m[2], "built in") && r.rule == nil {
			r.rule = append(r.rule, line)
			for i+1 < len(lines) && len(lines[i+1])-len(strings.TrimLeft(lines[i+1], " ")) > len(m[1]) {
				i++
				r.rule = append(r.rule, lines[i])
				if f := flagsRe.FindStringSubmatch(lines[i]); f != nil {
					r.flagsKept, _ = strconv.Atoi(f[1])
				}
			}
			continue
		}
		if problemRe.MatchString(line) && !zeroRe.MatchString(line) {
			r.problems = append(r.problems, strings.TrimSpace(line))
		}
	}
	return r
}
