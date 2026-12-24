package reads

// hideOwnerOnly takes out of an agent's view what only its owner is told: the login and the GitHub connection it waits for.
func hideOwnerOnly(view map[string]any) {
	for _, k := range []string{"needs_login", "needs_github"} {
		if view[k] != nil {
			view[k] = nil
		}
	}
}
