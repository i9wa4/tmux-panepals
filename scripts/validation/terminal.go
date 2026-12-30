package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const notice = "You've got mail. Run `panepals pop` to claim your next unread message and print its archived file path."
const noticeHead = "You've got mail. Run `panepals pop`"

var envelopes = regexp.MustCompile("(?s)<!-- message start -->.*?<!-- end of message -->")

func notices(line, role string) int {
	items := envelopes.FindAllString(line, -1)
	require(len(items) > 0 && strings.TrimSpace(envelopes.ReplaceAllString(line, "")) == "", "split notice: %q", line)
	for _, n := range items {
		require(strings.Count(n, notice) == 1 && strings.Contains(n, "Hello, "+role+"! You've got mail."), "corrupt notice %q", n)
	}
	return len(items)
}

func stty(args ...string) string {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = os.Stdin
	b, e := cmd.Output()
	check(e)
	return strings.TrimSpace(string(b))
}

// Keep reading keypresses while the recipient runs. Only complete submitted
// buffers authorize a POP. Redraws never trigger an action.
func terminal(id, mode string) {
	a := actorFromEnv(id)
	if a.session != "" {
		save(a.path("launch.json"), object{"role": a.role, "initial_prompt": false, "nonce": id})
	}
	saved := stty("-g")
	defer stty(saved)
	stty("raw", "-echo")
	if mode == "bracketed" {
		fmt.Print("\x1b[?2004h")
		defer fmt.Print("\x1b[?2004l")
	}
	var mu sync.Mutex
	var draft []byte
	var history []string
	submitted, completed := 0, 0
	progress := func() {
		save(a.path("terminal-progress.json"), object{"nonce": id, "submitted": submitted, "completed": completed})
	}
	render := func() { fmt.Print("\x1b[H\x1b[2J", strings.Join(history, "\r\n"), "\r\nagent> ", string(draft)) }
	queue := make(chan string, 128)
	render()
	go func() {
		defer func() {
			if e := recover(); e != nil {
				write(a.path("error.txt"), fmt.Sprint(e))
				os.Exit(1)
			}
		}()
		action := func(phase string) {
			out := runActor(phase, id)
			mu.Lock()
			defer mu.Unlock()
			history = append(history, strings.TrimSpace(out))
			history = history[max(len(history)-35, 0):]
			render()
		}
		action("setup")
		mu.Lock()
		progress()
		mu.Unlock()
		for line := range queue {
			for range notices(line, a.native) {
				action("notice")
			}
			mu.Lock()
			completed++
			progress()
			mu.Unlock()
		}
	}()
	defer close(queue)
	in := bufio.NewReader(os.Stdin)
	pasted := false
	absorbed, enters := 0, 0
	var last time.Time
	start := time.Now()
	for {
		b, e := in.ReadByte()
		if e == io.EOF {
			return
		}
		check(e)
		if b == 27 {
			var seq [5]byte
			_, e = io.ReadFull(in, seq[:])
			check(e)
			switch string(seq[:]) {
			case "[200~":
				pasted = true
			case "[201~":
				pasted = false
			default:
				panic("unexpected editor escape")
			}
			continue
		}
		mu.Lock()
		if (b == '\r' || b == '\n') && !pasted {
			appendJSON(a.path("keys.jsonl"), object{"at": time.Since(start).Seconds(), "key": "C-m"})
			rapid := time.Since(last) < 500*time.Millisecond
			last = time.Now()
			first := (a.scenario == "newline-retry" || a.scenario == "concurrent" || a.scenario == "approval-burst") && enters == 0
			if (a.role == "builder" || a.role == "approver") && (a.scenario == "absorbed-enter" || len(draft) > 0 && (first || a.scenario == "concurrent" && rapid)) {
				absorbed++
				enters++
				draft = append(draft, '\n')
				save(a.path("absorbed.json"), object{"enter_count": absorbed, "draft": string(draft)})
			} else {
				line := string(draft)
				draft = nil
				enters = 0
				if strings.TrimSpace(line) != "" {
					history = append(history, "agent> "+line)
					if a.scenario != "minimal-redraw" {
						history = append(history, "[terminal submission]", "[recipient work queued]", "[stdin ready]", "[waiting for next input]")
					}
					appendJSON(a.path("input.jsonl"), object{"text": line, "conversation": a.conversation})
					submitted++
					progress()
					select {
					case queue <- line:
					default:
						panic("editor queue full")
					}
				}
			}
		} else {
			draft = append(draft, b)
		}
		if in.Buffered() == 0 || b == '\r' || b == '\n' {
			render()
		}
		mu.Unlock()
	}
}

func runActor(phase, id string) string {
	c := exec.Command(executable(), "actor", phase, id)
	out, err := c.CombinedOutput()
	require(err == nil, "recipient %v: %s", err, out)
	return string(out)
}
