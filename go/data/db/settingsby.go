package db

// SettingsByMeta is the meta name that keeps who made agent's newest settings change (setting.set), for the restart that applies it to
// say who asked; "" or none says the daemon.
func SettingsByMeta(agent string) string { return "settings_applied:" + agent + ":by" }

// MoveModelMeta is the meta name that keeps the model a person's kept move of agent names (AgentView.pending_move's model), written to
// the agent only when the move runs; "" or none names no model.
func MoveModelMeta(agent string) string { return "move_model:" + agent }
