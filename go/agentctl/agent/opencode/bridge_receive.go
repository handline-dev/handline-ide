package opencode

import (
	"encoding/json"
	"fmt"
	"os"
)

func (b *bridgeState) receive(value map[string]any) error {
	method := stringField(value, "method")
	if method == "session/update" {
		return b.sessionUpdate(objectField(objectField(value, "params"), "update"))
	}
	if method != "" {
		if id, ok := value["id"]; ok {
			if method == "session/request_permission" {
				return b.permission(id, objectField(value, "params"))
			}
			return writeJSON(b.input, map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": -32601, "message": "not served"}})
		}
		return nil
	}
	id, ok := value["id"].(float64)
	if !ok {
		return nil
	}
	request, found := b.pending[int(id)]
	if !found {
		return nil
	}
	delete(b.pending, int(id))
	if problem := objectField(value, "error"); problem != nil {
		return b.refused(request, problem)
	}
	return b.finish(request, objectField(value, "result"))
}

func (b *bridgeState) finish(request bridgeRequest, result map[string]any) error {
	switch request.kind {
	case "initialize":
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		params := map[string]any{"cwd": cwd, "mcpServers": []any{}}
		method := "session/new"
		if b.resume != "" {
			method = "session/resume"
			params["sessionId"] = b.resume
		}
		return b.request(method, params, bridgeRequest{kind: "session"})
	case "session":
		b.updateModel(result)
		if b.model == "" {
			return fmt.Errorf("ACP session did not report its model")
		}
		b.session = stringField(result, "sessionId")
		if b.session == "" {
			b.session = b.resume
		}
		if b.session == "" {
			return fmt.Errorf("ACP session has no id")
		}
		if err := b.emit(map[string]any{"type": "init", "session": b.session, "launch": b.start}); err != nil {
			return err
		}
		if err := b.emit(map[string]any{"type": "ready", "hl": "opencode-init"}); err != nil {
			return err
		}
		waiting := b.waiting
		b.waiting = nil
		for _, message := range waiting {
			if err := b.user(message); err != nil {
				return err
			}
		}
		return nil
	case "steer":
		if stringField(result, "outcome") == "promptRequired" {
			if b.active != "" {
				b.deferred = append(b.deferred, request)
				return nil
			}
			return b.user(map[string]any{"type": "user", "uuid": request.uuid, "text": request.text})
		}
		return b.emit(map[string]any{"type": "command", "uuid": request.uuid, "state": "completed"})
	case "prompt":
		if err := b.mapper.flush(); err != nil {
			return err
		}
		b.active = ""
		reason := stringField(result, "stopReason")
		if err := b.emit(map[string]any{"type": "result", "subtype": reason, "usage": result["usage"], "model": b.model, "req": request.uuid, "session": b.session, "started": request.started, "reported_usd": b.reportedUSD}); err != nil {
			return err
		}
		state := "completed"
		if reason == "cancelled" {
			state = "cancelled"
		}
		if err := b.emit(map[string]any{"type": "command", "uuid": request.uuid, "state": state}); err != nil {
			return err
		}
		if err := b.emit(map[string]any{"type": "state", "state": "idle"}); err != nil {
			return err
		}
		return b.startDeferred()
	}
	return nil
}

func (b *bridgeState) startDeferred() error {
	deferred := b.deferred
	b.deferred = nil
	for _, message := range deferred {
		if err := b.user(map[string]any{"type": "user", "uuid": message.uuid, "text": message.text}); err != nil {
			return err
		}
	}
	return nil
}

func (b *bridgeState) updateModel(value map[string]any) {
	for _, item := range valueList(value, "configOptions") {
		option, _ := item.(map[string]any)
		if stringField(option, "id") == "model" {
			b.model = stringField(option, "currentValue")
		}
	}
}

func (b *bridgeState) permission(id any, params map[string]any) error {
	encoded, err := json.Marshal(id)
	if err != nil {
		return err
	}
	key := string(encoded)
	options := map[string]string{}
	for _, item := range valueList(params, "options") {
		option, _ := item.(map[string]any)
		options[stringField(option, "kind")] = stringField(option, "optionId")
	}
	b.asks[key] = permissionRequest{id: id, options: options}
	call := objectField(params, "toolCall")
	name, input := chatTool(stringField(call, "name"), objectField(call, "rawInput"))
	return b.emit(map[string]any{"type": "ask", "request": key, "tool": name, "input": input})
}

func valueList(value map[string]any, key string) []any {
	list, _ := value[key].([]any)
	return list
}

func (b *bridgeState) sessionUpdate(update map[string]any) error {
	switch stringField(update, "sessionUpdate") {
	case "config_option_update":
		b.updateModel(update)
	case "usage_update":
		cost := objectField(update, "cost")
		if amount, ok := cost["amount"].(float64); ok && stringField(cost, "currency") == "USD" {
			b.reportedUSD = &amount
		} else {
			b.reportedUSD = nil
		}
	}
	return b.mapper.update(update)
}

// refused answers a prompt or steer the agent refused; any other request that fails ends the session.
func (b *bridgeState) refused(request bridgeRequest, problem map[string]any) error {
	if request.kind != "prompt" && request.kind != "steer" {
		return fmt.Errorf("ACP %s: %v", request.kind, problem)
	}
	isPrompt := request.kind == "prompt"
	if isPrompt {
		b.active = ""
		if err := b.mapper.flush(); err != nil {
			return err
		}
		if err := b.emit(map[string]any{"type": "result", "session": b.session, "subtype": "error", "is_error": true}); err != nil {
			return err
		}
	}
	if err := b.emit(map[string]any{"type": "command", "uuid": request.uuid, "state": "refused"}); err != nil {
		return err
	}
	if !isPrompt {
		return nil
	}
	if err := b.emit(map[string]any{"type": "state", "state": "idle"}); err != nil {
		return err
	}
	return b.startDeferred()
}
