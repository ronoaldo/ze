package tui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/ronoaldo/ze/internal/agent"
	"github.com/ronoaldo/ze/internal/commands"
)

func TestTUI_Integration(t *testing.T) {
	// Mock dependencies
	dummyAgent := &agent.Agent{}

	cmdExecutor := func(a *agent.Agent, input string) (string, error) {
		if input == "/quit" {
			return "", commands.ErrQuit
		}
		return "command output", nil
	}
	agentExecutor := func(ctx context.Context, input string) (string, agent.AgentStats, error) {
		return "agent response to " + input, agent.AgentStats{}, nil
	}

	h := NewInputHandler(cmdExecutor, agentExecutor)

	t.Run("Basic Input/Output Flow", func(t *testing.T) {
		input := "hello\n"
		r := strings.NewReader(input)
		w := &bytes.Buffer{}

		tui := NewTestTUI(r, w)

		err := tui.Run(context.Background(), func(ctx context.Context, msg string) (string, agent.AgentStats, error) {
			return h.Process(ctx, dummyAgent, msg)
		}, nil)

		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("unexpected error: %v", err)
		}

		output := w.String()
		if !strings.Contains(output, "agent response to hello") {
			t.Errorf("expected output to contain 'agent response to hello', got %q", output)
		}
	})

	t.Run("Command Execution", func(t *testing.T) {
		input := "/help\n"
		r := strings.NewReader(input)
		w := &bytes.Buffer{}

		tui := NewTestTUI(r, w)

		err := tui.Run(context.Background(), func(ctx context.Context, msg string) (string, agent.AgentStats, error) {
			return h.Process(ctx, dummyAgent, msg)
		}, nil)

		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("unexpected error: %v", err)
		}

		output := w.String()
		if !strings.Contains(output, "command output") {
			t.Errorf("expected output to contain 'command output', got %q", output)
		}
	})
}

type recordingTerminal struct {
	raw     bool
	enables int
}

func (*recordingTerminal) getTerminalSize() (int, int) { return 80, 24 }

func (term *recordingTerminal) enableRawMode() (any, error) {
	term.raw = true
	term.enables++
	return term, nil
}

func (term *recordingTerminal) disableRawMode(any) error {
	term.raw = false
	return nil
}

func TestTUI_Run_RestoresSignalsWhileHandlingInput(t *testing.T) {
	term := &recordingTerminal{}
	ui := NewTestTUI(strings.NewReader("a\nb\n"), io.Discard)
	ui.term = term
	if err := ui.EnableRawMode(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var inputs []string
	err := ui.Run(ctx, func(_ context.Context, msg string) (string, agent.AgentStats, error) {
		if term.raw {
			t.Error("Ctrl+C is still a raw byte while the handler is running")
		}
		inputs = append(inputs, msg)
		if msg == "a" {
			return "", agent.AgentStats{}, ErrSkipLine
		}
		cancel()
		return "", agent.AgentStats{}, nil
	}, nil)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run returned %v, want context.Canceled", err)
	}
	if strings.Join(inputs, ",") != "a,b" || term.enables != 2 || term.raw {
		t.Fatalf("inputs = %q, raw prompts = %d, left raw = %v", inputs, term.enables, term.raw)
	}
}
