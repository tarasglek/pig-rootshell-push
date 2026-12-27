// Package rootshellpush sends PiG's finished, failed and waiting events to the
// RootShell app through rootshell-notify.
//
// It is a Go version of the extension "rootshell-notify install pi" writes. That
// one is JavaScript, so PiG starts a Node process of about 70 MB per chat for it.
// This one shares the Go process that already runs the Claude bridge.
package rootshellpush

import (
	"crypto/rand"
	"encoding/json"
	"os/exec"
	"sync"
	"syscall"
	"time"

	sdk "github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	maxText     = 4096
	promptDelay = 2 * time.Second
)

type payload struct {
	Event      string `json:"hook_event_name"`
	SessionID  string `json:"session_id"`
	Cwd        string `json:"cwd"`
	EventID    string `json:"event_id"`
	Message    string `json:"message,omitempty"`
	LastText   string `json:"last_assistant_message,omitempty"`
	StopReason string `json:"stop_reason,omitempty"`
}

type notifier struct {
	mu     sync.Mutex
	end    *payload // agent_end is only a candidate until agent_settled
	prompt *time.Timer
	send   func(payload)
}

// reset forgets the unsent events; a new run or an answered prompt makes them stale.
func (n *notifier) reset() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.end = nil
	n.stopPrompt()
}

func (n *notifier) stopPrompt() {
	if n.prompt != nil {
		n.prompt.Stop()
		n.prompt = nil
	}
}

func (n *notifier) agentEnd(session, cwd string, data map[string]any) {
	text, reason := lastAssistant(data)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.end = nil
	n.stopPrompt()
	switch reason {
	case "stop", "length", "error":
		n.end = &payload{Event: "agent_end", SessionID: session, Cwd: cwd,
			EventID: rand.Text(), LastText: text, StopReason: reason}
	}
}

func (n *notifier) settled(data map[string]any, pending bool) {
	n.mu.Lock()
	end := n.end
	n.end = nil
	n.mu.Unlock()
	if aborted, _ := data["aborted"].(bool); end == nil || aborted || pending {
		return
	}
	n.send(*end)
}

func (n *notifier) promptStart(session, cwd string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.prompt != nil {
		return
	}
	p := payload{Event: "input_required", SessionID: session, Cwd: cwd,
		EventID: rand.Text(), Message: "User input required."}
	n.prompt = time.AfterFunc(promptDelay, func() { n.send(p) })
}

// lastAssistant returns the text and stop reason of the last assistant message.
// Thinking, tool calls and provider errors are left out.
func lastAssistant(data map[string]any) (text, reason string) {
	messages, _ := data["messages"].([]any)
	for i := len(messages) - 1; i >= 0; i-- {
		m, _ := messages[i].(map[string]any)
		if m["role"] != "assistant" {
			continue
		}
		reason, _ = m["stopReason"].(string)
		parts, _ := m["content"].([]any)
		for _, part := range parts {
			p, _ := part.(map[string]any)
			if s, ok := p["text"].(string); ok && p["type"] == "text" {
				if text != "" {
					text += "\n"
				}
				text += s
			}
		}
		if r := []rune(text); len(r) > maxText {
			text = string(r[:maxText])
		}
		return text, reason
	}
	return "", ""
}

// deliver hands the event to rootshell-notify and does not wait for the network.
// The child has its own session, so it finishes even when PiG quits first.
// Errors are dropped: a notification must never disturb the agent.
func deliver(p payload) {
	body, err := json.Marshal(p)
	if err != nil {
		return
	}
	cmd := exec.Command("rootshell-notify", "hook", "--agent", "pi")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	in, err := cmd.StdinPipe()
	if err != nil || cmd.Start() != nil {
		return
	}
	_, _ = in.Write(body) // always fits in the pipe buffer
	_ = in.Close()
	go func() { _ = cmd.Wait() }()
}

func Extension() *sdk.Extension {
	n := &notifier{send: deliver}
	ext := sdk.New("pig-rootshell-push")

	// Runs without a UI are subagents and scripts; nobody waits for those.
	on := func(name string, handle func(ctx sdk.Context, session string, data map[string]any)) {
		ext.OnEvent(name, func(ctx sdk.Context, data map[string]any) (any, error) {
			if !ctx.HasUI() {
				return nil, nil
			}
			if id, err := ctx.GetSessionID(); err == nil && id != "" {
				handle(ctx, id, data)
			}
			return nil, nil
		})
	}
	reset := func(sdk.Context, string, map[string]any) { n.reset() }
	for _, name := range []string{"session_start", "session_tree", "session_shutdown", "agent_start", "ui_prompt_end"} {
		on(name, reset)
	}
	on("agent_end", func(ctx sdk.Context, id string, data map[string]any) { n.agentEnd(id, ctx.Cwd(), data) })
	on("agent_settled", func(ctx sdk.Context, _ string, data map[string]any) {
		pending, _ := ctx.HasPendingMessages()
		n.settled(data, pending)
	})
	on("ui_prompt_start", func(ctx sdk.Context, id string, _ map[string]any) { n.promptStart(id, ctx.Cwd()) })
	return ext
}
