package rootshellpush

import (
	"testing"
	"testing/synctest"
	"time"
)

func run(reason string, content ...any) map[string]any {
	return map[string]any{"messages": []any{
		map[string]any{"role": "user", "content": "secret prompt"},
		map[string]any{"role": "assistant", "stopReason": reason, "content": content},
		map[string]any{"role": "toolResult"},
	}}
}

func text(s string) any { return map[string]any{"type": "text", "text": s} }

func recorder() (*notifier, *[]payload) {
	var sent []payload
	return &notifier{send: func(p payload) { sent = append(sent, p) }}, &sent
}

func TestFinishedAndFailed(t *testing.T) {
	for _, reason := range []string{"stop", "length", "error"} {
		n, sent := recorder()
		thinking := map[string]any{"type": "thinking", "thinking": "private"}
		n.agentEnd("s", "/w", run(reason, thinking, text("one"), text("two")))
		if len(*sent) != 0 {
			t.Fatalf("%s: sent before agent_settled", reason)
		}
		n.settled(nil, false)
		n.settled(nil, false)
		if len(*sent) != 1 {
			t.Fatalf("%s: sent %d, want 1", reason, len(*sent))
		}
		p := (*sent)[0]
		if p.LastText != "one\ntwo" || p.StopReason != reason || p.SessionID != "s" || p.Cwd != "/w" || p.EventID == "" {
			t.Fatalf("%s: got %+v", reason, p)
		}
	}
}

func TestSilent(t *testing.T) {
	cases := map[string]func(*notifier){
		"aborted message": func(n *notifier) { n.agentEnd("s", "/w", run("aborted")); n.settled(nil, false) },
		"aborted settle": func(n *notifier) {
			n.agentEnd("s", "/w", run("stop", text("x")))
			n.settled(map[string]any{"aborted": true}, false)
		},
		"queued message": func(n *notifier) { n.agentEnd("s", "/w", run("stop", text("x"))); n.settled(nil, true) },
		"new run":        func(n *notifier) { n.agentEnd("s", "/w", run("stop", text("x"))); n.reset(); n.settled(nil, false) },
		"no messages":    func(n *notifier) { n.agentEnd("s", "/w", nil); n.settled(nil, false) },
	}
	for name, f := range cases {
		n, sent := recorder()
		f(n)
		if len(*sent) != 0 {
			t.Errorf("%s: sent %+v", name, *sent)
		}
	}
}

func TestPrompt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n, sent := recorder()
		n.promptStart("s", "/w")
		time.Sleep(promptDelay / 2)
		n.reset() // answered quickly
		time.Sleep(2 * promptDelay)
		synctest.Wait()
		if len(*sent) != 0 {
			t.Fatalf("answered prompt sent %+v", *sent)
		}
		n.promptStart("s", "/w")
		time.Sleep(2 * promptDelay)
		synctest.Wait()
		if len(*sent) != 1 || (*sent)[0].Event != "input_required" {
			t.Fatalf("waiting prompt sent %+v", *sent)
		}
	})
}
