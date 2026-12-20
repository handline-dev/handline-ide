package session

import (
	"path"
	"slices"
	"strings"
)

// testsOnly is HeavyRun's command: the test runs of @build-test, not its builds, whose output (a binary, a package) would stay on the
// lent Mac.
const testsOnly = "@test"

// testVerbs are the operands that make a test run, by tool; any other tool's first operand.
var testVerbs = map[string]map[string]bool{
	"gradle":     {"test": true, "check": true},
	"mvn":        {"test": true, "verify": true},
	"xcodebuild": {"test": true, "test-without-building": true},
	"":           {"test": true, "bench": true, "nextest": true},
}

// testRun is whether a @build-test command (name and the words after it) runs tests rather than a build.
func testRun(name string, rest []string) bool {
	if name == "gradlew" || name == "mvnw" {
		name = strings.TrimSuffix(name, "w")
	}
	switch {
	case name == "pytest" || name == "vitest" || name == "jest" || strings.HasPrefix(name, "python"):
		return true
	case (name == "uv" || name == "poetry") && len(rest) > 1:
		return testRun(path.Base(rest[1]), rest[2:])
	case runners[name]:
		i := firstArg(name, rest)
		script := path.Base(rest[i]) // preset found a script, so i >= 0
		return script == "test" || script == "vitest" || script == "jest" || strings.HasPrefix(script, "test:")
	}
	ops := operands(rest, valueFlags[name])
	switch name {
	case "gradle", "mvn", "xcodebuild":
		return slices.ContainsFunc(ops, func(v string) bool { return testVerbs[name][v[strings.LastIndex(v, ":")+1:]] })
	}
	return len(ops) > 0 && testVerbs[""][ops[0]]
}
