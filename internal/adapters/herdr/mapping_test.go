package herdr

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kriuchkov/herdr-scope/internal/domain"
)

func TestTheLaunchCwdStandsInForAMissingForegroundOne(t *testing.T) {
	codex, launch, title := "codex", "/home/user/src/notes", "notes"
	agent := Mapper{Home: "/home/user"}.agent(wireAgent{PaneID: "w1:p1", Agent: &codex, Cwd: &launch, TerminalTitleStripped: &title})
	assert.Equal(t, "Codex", agent.Title, "a title naming only the launch directory becomes the vendor")
}

func TestASessionInTwoPanesNamesNeither(t *testing.T) {
	claude := "claude"
	pane := func(id, terminal, session string) wireAgent {
		a := wireAgent{PaneID: id, TerminalID: terminal, Agent: &claude, AgentStatus: "working"}
		if session != "" {
			a.AgentSession = &wireAgentSession{Agent: claude, Value: session}
		}
		return a
	}
	// The second pane resumed the first one's session in another folder.
	agents := Mapper{}.Agents([]wireAgent{
		pane("w3:p1", "term_b", "s1"),
		pane("w6:p1", "term_a", "s1"),
		pane("w5:p1", "term_c", "s2"),
		{PaneID: "w7:p1", TerminalID: "term_d", AgentSession: &wireAgentSession{Value: "s2"}},
	})

	ids := make([]domain.AgentID, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.ID)
	}
	assert.Equal(t, []domain.AgentID{"term:term_b", "term:term_a", "claude:s2"}, ids,
		"a shared session goes to its terminals, and an unlisted entry shares nothing")
}
