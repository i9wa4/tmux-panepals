package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

func benchmark(args []string) {
	flags := flag.NewFlagSet("benchmark", flag.ExitOnError)
	candidate := flags.String("candidate", "", "binary")
	baseline := flags.String("baseline", "", "baseline binary")
	samples := flags.Int("samples", 12, "samples per group")
	history := flags.Int("history", 100, "retained mail")
	workers := flags.Int("concurrency", 4, "parallel calls")
	verify := flags.Bool("check", false, "verify diagnostic invariants")
	check(flags.Parse(args))
	require(*candidate != "" && *samples >= 2 && *samples <= 100 && *history >= 1 && *history <= 500 && *workers >= 1 && *workers <= 16, "invalid benchmark arguments")
	result := object{}
	if *baseline != "" {
		result["baseline"] = measure(*baseline, *samples, *history, *workers)
	}
	m := measure(*candidate, *samples, *history, *workers)
	result["candidate"] = m
	fmt.Println(encoded(result))
	if *verify {
		require(m["supports_refresh"] == true && m["log_files"].(int) > 0 && m["incomplete_logs"] == 0 && m["raw_capture_files"] == 0 && m["raw_capture_bytes"] == int64(0), "benchmark evidence incomplete")
	}
}

func measure(bin string, samples, history, workers int) object {
	f := newFixture(bin)
	defer os.RemoveAll(f.root)
	defer f.stop()
	write(f.home+"/.config/panepals/panepals.md", "## `edges`\n```mermaid\ngraph LR\nbuilder --- peer\n```\n## `builder`\nWorker\n## `peer`\nPeer\n")
	b := f.tmux("new-session", "-d", "-s", "work", "-c", f.work, "-P", "-F", "#{pane_id}", "exec sleep 180")
	p := f.tmux("split-window", "-d", "-t", b, "-c", f.work, "-P", "-F", "#{pane_id}", "exec sleep 180")
	f.tmux("select-pane", "-t", b, "-T", "builder")
	f.tmux("select-pane", "-t", p, "-T", "peer")
	groups := object{}
	group := func(name string, before, fn func()) {
		values := make([]float64, samples)
		for i := range values {
			if before != nil {
				before()
			}
			start := time.Now()
			fn()
			values[i] = float64(time.Since(start)) / 1e6
		}
		slices.Sort(values)
		groups[name] = object{"samples": samples, "median_ms": (values[samples/2] + values[(samples-1)/2]) / 2, "p95_ms": values[(95*samples+99)/100-1]}
	}
	pop := func() { decode(f.cli(b, "", "pop")) }
	pop()
	refresh := func() { decode(f.cli(b, "", "get-status", "--refresh")) }
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	err := command(ctx, f.work, f.caller(b), f.bin, "help", "get-status").Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		check(err)
	}
	check(ctx.Err())
	supports := err == nil
	if supports {
		group("refresh_idle", nil, refresh)
		group("oneline_cached", nil, func() { f.cli(b, "", "get-status", "--oneline") })
		group("refresh_due", func() {
			paths := glob(f.state + "/%status/*/status.json")
			require(len(paths) == 1, "expected one fixture status file")
			snap := decode(read(paths[0]))
			for _, s := range list(snap, "sessions") {
				for _, w := range list(s.(object), "windows") {
					for _, pane := range list(w.(object), "panes") {
						if c := sub(pane.(object), "capture"); c != nil {
							c["at"] = "2000-01-01T00:00:00Z"
							c["changed_at"] = nil
						}
					}
				}
			}
			save(paths[0], snap)
		}, refresh)
	}
	for _, n := range []int{0, history} {
		for i := range n {
			f.cli(b, fmt.Sprintf("deterministic benchmark item %d\n", i), "send-heredoc", "--to", "peer")
			f.cli(p, "", "pop")
		}
		group(fmt.Sprintf("pop_history_%d", n), nil, pop)
		group(fmt.Sprintf("status_history_%d", n), nil, func() { decode(f.cli(b, "", "get-status")) })
		group(fmt.Sprintf("parallel_%d_history_%d", workers, n), nil, func() { parallel(workers, func(int) { pop() }) })
	}
	outcomes, captures := map[string]int{}, map[string]int{}
	logs := workspaceFiles(f.state, "agents/*/logs/*/inv-*.jsonl")
	incomplete, files := 0, 0
	var logBytes, total, rawBytes int64
	for _, path := range logs {
		data := read(path)
		logBytes += int64(len(data))
		lines := strings.Split(strings.TrimSpace(data), "\n")
		end := decode(lines[len(lines)-1])
		if end["event"] != "end" {
			incomplete++
		}
		outcome := str(end, "outcome")
		if outcome == "" {
			outcome = "incomplete"
		}
		outcomes[outcome]++
		capture := str(sub(end, "facts"), "capture_result")
		if capture == "" {
			capture = "not_attempted"
		}
		captures[capture]++
	}
	check(filepath.WalkDir(f.root+"/state", func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			i, e := d.Info()
			if e != nil {
				return e
			}
			total += i.Size()
			files++
		}
		return nil
	}))
	raw := append(glob(f.state+"/%status/*/history/*.json"), workspaceFiles(f.state, "runtime/observations/*-p*.json")...)
	for _, p := range raw {
		i, e := os.Stat(p)
		check(e)
		rawBytes += i.Size()
	}
	return object{"supports_refresh": supports, "state_files": files, "state_bytes": total, "raw_capture_files": len(raw), "raw_capture_bytes": rawBytes, "binary": f.bin, "samples_per_group": samples, "history_messages": history, "concurrency": workers, "groups": groups, "log_files": len(logs), "log_bytes": logBytes, "incomplete_logs": incomplete, "log_outcomes": outcomes, "capture_outcomes": captures}
}
