package compose

// machineUp is whether a machine is up now, as the node registry reads it; nil when there is no registry, which takes every machine for up.
func machineUp(cfg Config) func(node string) bool {
	if cfg.Nodes == nil {
		return nil
	}
	return func(node string) bool { return cfg.Nodes.State(node).Up }
}
