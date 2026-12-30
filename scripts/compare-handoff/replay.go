package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const (
	task       = "session-context --view task"
	plain      = "session-context"
	verify     = "session-context --view verify"
	review     = "session-context --view review"
	delivery   = "session-context --view delivery"
	checkpoint = "checkpoint-show"
	lookup     = "task-show 3"
	history    = "session-history"
)

// The continuing path in cmd/wip/worker_handoff_test.go records only read
// calls. Keep each pickup, check and checkpoint in its original position.
var schedule = []struct {
	phase    string
	commands []string
}{
	{"A", []string{
		task, plain, verify, checkpoint, plain, // Page 1
		task, plain, verify, checkpoint, plain, // Page 2
		task, lookup, plain, verify, checkpoint, plain, // Page 3
		task, plain, verify, checkpoint, plain, // Page 4
		task, plain, verify, checkpoint, plain, // Page 5
		checkpoint, // Save before testing
	}},
	{"B", []string{
		checkpoint, task, task, task, plain, verify, checkpoint, plain, plain, // Testing and interruption
		task, checkpoint, plain, verify, verify, verify, checkpoint, plain, // Resume and retry
		task, plain, plain, review, // First review
		review, checkpoint, plain, checkpoint, // Finding 2
		review, checkpoint, plain, checkpoint, // Finding 1
		verify, verify, review, plain, // Repeat testing and review
		delivery, plain, delivery, plain, plain, checkpoint, history, // Delivery and finish
	}},
}

type observation struct {
	command string
	reply   any
	digest  string
}

type position struct {
	trial, phase string
	row          int
}

func (p position) fail(field, reason string) error {
	if len(field) > 144 {
		field = field[:144] + "..."
	}
	field = strings.Map(func(r rune) rune {
		if r < 32 || r > 126 {
			return '?'
		}
		return r
	}, field)
	return fmt.Errorf("%s %s%d %s: %s", p.trial, p.phase, p.row, field, reason)
}

func compare(left, right string, open opener) error {
	first, err := readTrial("left", left, open)
	if err != nil {
		return err
	}
	second, err := readTrial("right", right, open)
	if err != nil {
		return err
	}
	for i, phase := range schedule {
		for j := range phase.commands {
			a, b := first[i][j], second[i][j]
			p := position{"right", phase.phase, j + 1}
			if a.digest != b.digest {
				return p.fail("live_digest", "differs from left")
			}
			if field := difference("reply", a.reply, b.reply); field != "" {
				return p.fail(field, "differs from left")
			}
		}
	}
	return nil
}

func readTrial(name, dir string, open opener) ([][]observation, error) {
	var result [][]observation
	var run trial
	for _, phase := range schedule {
		p := position{name, phase.phase, 1}
		file, err := open(filepath.Join(dir, phase.phase+".jsonl"))
		if err != nil {
			return nil, p.fail("file", "cannot open phase")
		}
		rows, err := run.readPhase(file, p, phase.commands)
		closeErr := file.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, p.fail("file", "cannot close phase")
		}
		result = append(result, rows)
	}
	return result, nil
}

func (run *trial) readPhase(input io.Reader, p position, commands []string) ([]observation, error) {
	reader := bufio.NewReader(input)
	var rows []observation
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && err != io.EOF {
			return nil, p.fail("file", "read failed")
		}
		if len(line) == 0 {
			if len(rows) < len(commands) {
				return nil, p.fail("command", "missing "+commands[len(rows)])
			}
			return rows, nil
		}
		if len(rows) == len(commands) {
			return nil, p.fail("command", "unexpected extra row")
		}
		row, err := decodeRow(line, p, commands[len(rows)])
		if err != nil {
			return nil, err
		}
		if err := run.validate(p, row); err != nil {
			return nil, err
		}
		rows = append(rows, row)
		p.row++
	}
}

func decodeRow(line []byte, p position, expected string) (observation, error) {
	var fields map[string]any
	decoder := json.NewDecoder(bytes.NewReader(line))
	decoder.UseNumber()
	if !jsontext.Value(line).IsValid() || decoder.Decode(&fields) != nil || fields == nil {
		return observation{}, p.fail("row", "invalid JSON object")
	}
	if fields["command"] != expected {
		return observation{}, p.fail("command", "expected "+expected)
	}
	if fields["reply"] == nil {
		return observation{}, p.fail("reply", "missing reply")
	}
	digest, ok := fields["live_digest"].(string)
	if !ok || digest == "" {
		return observation{}, p.fail("live_digest", "missing digest")
	}
	if len(fields) != 3 {
		return observation{}, p.fail("row", "unexpected field")
	}
	return observation{expected, fields["reply"], digest}, nil
}
