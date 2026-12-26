package helpers

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	reCheckbox    = regexp.MustCompile(`^(\s*-\s*\[[^\]]*\]\s*)(.*)$`)
	reLeadingTime = regexp.MustCompile(`^(\d+m(?:\s*\+\s*\d+m)*)(\s+.*|$)`)
)

func AddTimeToTask(lineNum, addMins int, filePath, rawLine string) (string, error) {
	if addMins <= 0 {
		return "", nil
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}

	lines := strings.Split(string(data), "\n")

	target := -1

	if lineNum >= 0 && lineNum < len(lines) && lines[lineNum] == rawLine {
		target = lineNum
	} else {
		for i, l := range lines {
			if l == rawLine {
				target = i
				break
			}
		}
	}

	if target == -1 {
		return "", fmt.Errorf("task line not found in %s", filePath)
	}

	m := reCheckbox.FindStringSubmatch(lines[target])
	if m == nil {
		return "", fmt.Errorf("line %d is not a checkbox task", target+1)
	}

	prefix := m[1]
	if !strings.HasSuffix(prefix, " ") {
		prefix += " "
	}
	rest := m[2]

	var timeChain string
	if tm := reLeadingTime.FindStringSubmatch(rest); tm != nil {
		timeChain = fmt.Sprintf("%s + %dm", tm[1], addMins)
		lines[target] = prefix + timeChain + tm[2]
	} else {
		timeChain = fmt.Sprintf("%dm", addMins)
		lines[target] = prefix + timeChain + " " + rest
	}

	if err := os.WriteFile(filePath, []byte(strings.Join(lines, "\n")), 0644); err != nil {
		return "", err
	}

	return timeChain, nil
}
