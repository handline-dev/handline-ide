package session

// BootsSimulator is whether a Bash script boots a simulator (the @simulator preset): a simulator runs under launchd, so the agent whose
// call booted it is read from these calls.
func BootsSimulator(script string) bool {
	for _, w := range Commands(script) {
		if preset(w) == "@simulator" {
			return true
		}
	}
	return false
}
