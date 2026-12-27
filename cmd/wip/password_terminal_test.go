package main_test

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPasswordTerminal(t *testing.T) {
	home, binary, _ := isolated(t)
	seed := passwordCommand(t, binary, "password-set", "--stdin")
	seed.Stdin = strings.NewReader("private-input")
	output(t, seed)
	max := strings.Repeat("é", 2048)
	for _, tc := range []struct {
		name, input string
		flags       []string
		code        int
	}{
		{"match", "private-input\rprivate-input\r", nil, 0},
		{"queued", max + "\n" + max + "\n", []string{"--json"}, 0},
		{"overflow", max + "x\n" + max + "x\n", nil, 1},
		{"mismatch", "private-input\nother\n", nil, 1},
		{"cancel", "private-input\n\x03", nil, 1},
		{"stdin", "", []string{"--stdin"}, 1},
		{"broken-before", "", nil, 1},
		{"broken-first", "private-input", nil, 1},
		{"broken-second", "private-input", nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer master.Close()
			fd := int(master.Fd())
			if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
				t.Fatal(err)
			}
			index, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
			if err != nil {
				t.Fatal(err)
			}
			slave, err := os.OpenFile("/dev/pts/"+strconv.Itoa(index), os.O_RDWR|unix.O_NOCTTY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer slave.Close()
			term := func() unix.Termios {
				state, err := unix.IoctlGetTermios(int(slave.Fd()), unix.TCGETS)
				if err != nil {
					t.Fatal(err)
				}
				return *state
			}
			before := term()
			cmd := passwordCommand(t, binary, append([]string{"password-set"}, tc.flags...)...)
			cmd.Stdin = slave
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
			var out bytes.Buffer
			cmd.Stdout = &out
			if strings.HasPrefix(tc.name, "broken-") {
				path := home + "/config/wip/dashboard-password"
				old, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				pipe, writer, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				defer pipe.Close()
				defer writer.Close()
				cmd.Stderr = writer
				if tc.name == "broken-before" {
					pipe.Close()
				}
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				defer func() {
					if cmd.ProcessState == nil {
						cmd.Process.Kill()
						cmd.Wait()
					}
				}()
				writer.Close()
				reader := bufio.NewReader(pipe)
				if tc.name != "broken-before" {
					if text, err := reader.ReadString(':'); err != nil || text != "New dashboard password:" {
						t.Fatal("missing initial prompt")
					}
					if tc.name == "broken-second" {
						if _, err := master.WriteString(tc.input + "\n"); err != nil {
							t.Fatal(err)
						}
						if text, err := reader.ReadString(':'); err != nil || text != "\nConfirm password:" {
							t.Fatal("missing confirmation prompt")
						}
					}
					pipe.Close()
					if _, err := master.WriteString(tc.input + "\n"); err != nil {
						t.Fatal(err)
					}
				}
				cmd.Wait()
				current, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(old, current) || cmd.ProcessState.ExitCode() != 1 || out.Len() != 0 || term() != before {
					t.Fatalf("broken pipe: exit %d, restored %t, unchanged %t", cmd.ProcessState.ExitCode(), term() == before, bytes.Equal(old, current))
				}
				return
			}
			diagnostics, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cmd.Process.Kill()
					cmd.Wait()
				}
			}()
			reader := bufio.NewReader(diagnostics)
			var prompt string
			if tc.input != "" {
				prompt, err = reader.ReadString(':')
				if err != nil || prompt != "New dashboard password:" || term().Lflag&unix.ECHO != 0 {
					t.Fatal("missing hidden prompt")
				}
				if _, err = master.WriteString(tc.input); err != nil {
					t.Fatal(err)
				}
			}
			tail, err := io.ReadAll(reader)
			if err != nil {
				t.Fatal(err)
			}
			prompt += string(tail)
			cmd.Wait()
			if cmd.ProcessState.ExitCode() != tc.code || term() != before || strings.Contains(prompt, "private-input") || strings.Contains(out.String(), "private-input") {
				t.Fatal("wrong exit, terminal settings or output")
			}
			if tc.code == 0 && prompt != "New dashboard password:\nConfirm password:\n" {
				t.Fatal("wrong prompts")
			}
			if tc.code != 0 && out.Len() != 0 {
				t.Fatal("unexpected success output")
			}
			if tc.name == "queued" && out.String() != "{\"enabled\":true}\n" {
				t.Fatal("wrong JSON")
			}
			if tc.name == "stdin" && strings.Contains(prompt, "New dashboard password") {
				t.Fatal("unexpected prompt")
			}
			if ready, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, 0); err != nil || ready != 0 {
				t.Fatal("terminal echoed input")
			}
		})
	}
	redirected := passwordCommand(t, binary, "password-set")
	redirected.Stdin = strings.NewReader("private-input\nprivate-input\n")
	rejectPassword(t, redirected, 1)
}
