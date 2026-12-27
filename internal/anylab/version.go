package anylab

// Minimal SemVer 2.0.0 comparison for the client-side update decision
// (contract section 05: the server's update_available flag is advisory; the
// client decides by comparing versions itself).

import (
	"errors"
	"strconv"
	"strings"
)

type semver struct {
	major, minor, patch int
	pre                 string
}

func parseVersion(value string) (semver, error) {
	value = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "v"))
	core, pre, _ := strings.Cut(value, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return semver{}, errors.New("version is not a valid SemVer 2.0.0 core: " + value)
	}
	numbers := [3]int{}
	for index, part := range parts {
		number, err := strconv.Atoi(part)
		if err != nil || number < 0 || len(part) == 0 || (len(part) > 1 && part[0] == '0') {
			return semver{}, errors.New("version is not a valid SemVer 2.0.0 core: " + value)
		}
		numbers[index] = number
	}
	if strings.Contains(pre, "+") {
		return semver{}, errors.New("build metadata versions are not comparable here: " + value)
	}
	return semver{major: numbers[0], minor: numbers[1], patch: numbers[2], pre: pre}, nil
}

// compareVersions returns -1, 0, or 1 for a < b, a == b, a > b. A version
// with pre-release sorts below the same core without one (SemVer rule 11).
func compareVersions(a, b string) int {
	// A pair with any unparseable side is not decidable: report equality so
	// the caller treats it as "no update" instead of guessing.
	left, leftErr := parseVersion(a)
	right, rightErr := parseVersion(b)
	if leftErr != nil || rightErr != nil {
		return 0
	}
	if left.major != right.major {
		return sign(left.major - right.major)
	}
	if left.minor != right.minor {
		return sign(left.minor - right.minor)
	}
	if left.patch != right.patch {
		return sign(left.patch - right.patch)
	}
	switch {
	case left.pre == right.pre:
		return 0
	case left.pre == "":
		return 1
	case right.pre == "":
		return -1
	}
	return sign(strings.Compare(left.pre, right.pre))
}

func sign(value int) int {
	if value < 0 {
		return -1
	}
	if value > 0 {
		return 1
	}
	return 0
}
