package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type paths []string

func (p *paths) String() string     { return strings.Join(*p, ",") }
func (p *paths) Set(s string) error { *p = append(*p, abs(s)); return nil }

type options struct {
	bin, config, output, which, agent, mode, editor, codex, model, launch, repo string
	baseline, builtin                                                           bool
	depth, seconds                                                              int
	skills                                                                      paths
}

func (o options) timeout() time.Duration { return time.Duration(o.seconds) * time.Second }
func main() {
	defer func() {
		if err := recover(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}()
	require(len(os.Args) >= 2, "choose notification, recursive, benchmark or visibility")
	args := os.Args[2:]
	switch os.Args[1] {
	case "actor":
		actorFromEnv(args[1]).action(args[0])
	case "terminal":
		terminal(args[0], args[1])
	case "benchmark":
		benchmark(args)
	case "notification", "recursive":
		matrix(os.Args[1], args)
	case "visibility":
		visibility()
	default:
		panic("unknown validation command")
	}
}

func matrix(kind string, args []string) {
	var o options
	recursive := kind == "recursive"
	fs := flag.NewFlagSet(kind, flag.ExitOnError)
	fs.StringVar(&o.bin, "postman", "", "PanePals executable")
	fs.StringVar(&o.config, "postman-md", "", "configuration fixture")
	fs.StringVar(&o.repo, "root", ".", "checkout")
	fs.StringVar(&o.which, "case", "all", "scenario")
	fs.StringVar(&o.output, "output", "", "JSON report")
	scenarios := strings.Fields("rally busy concurrent parent-child child-parent approval rejected disabled absorbed-enter newline-retry minimal-redraw approval-burst")
	editors := []string{"plain", "bracketed"}
	if recursive {
		fs.StringVar(&o.launch, "launch", "", "builtin preset")
		fs.BoolVar(&o.builtin, "builtin", false, "use built-in policy")
		fs.Var(&o.skills, "skill-root", "skill metadata root")
		fs.IntVar(&o.depth, "depth", 6, "branch depth")
		fs.IntVar(&o.seconds, "timeout", 360, "seconds per case")
		scenarios = strings.Fields("root chain branch declined missing")
		editors = []string{"plain"}
	} else {
		fs.StringVar(&o.agent, "agent", "fixture", "fixture or codex")
		fs.StringVar(&o.mode, "mode", "mock", "mock or live")
		fs.StringVar(&o.editor, "terminal", "both", "plain, bracketed or both")
		fs.StringVar(&o.codex, "codex", "codex", "Codex executable")
		fs.StringVar(&o.model, "model", "gpt-6-luna", "Codex model")
		fs.BoolVar(&o.baseline, "baseline", false, "negative control")
		fs.IntVar(&o.seconds, "timeout", 30, "seconds per step")
	}
	check(fs.Parse(args))
	require(o.bin != "" && fs.NArg() == 0, "specify --postman")
	o.repo = abs(o.repo)
	if recursive {
		require(o.depth >= 4 && o.depth <= 12, "depth must be 4..12")
		require(!o.builtin || o.which == "root" && o.config == "" && len(o.skills) == 0, "builtin requires root without overrides")
		require(o.launch == "" || o.builtin && (o.launch == "env-a" || o.launch == "env-b"), "invalid launch")
	} else {
		require(o.agent == "fixture" || o.agent == "codex", "invalid agent")
		require(o.mode == "mock" || o.mode == "live" && o.agent == "codex", "invalid mode")
		require(!o.baseline || o.which == "rally", "baseline requires rally")
		require(o.config == "" || slices.Contains([]string{"rally", "approval", "rejected"}, o.which), "invalid template case")
		if o.agent == "codex" {
			editors = []string{"bracketed"}
			scenarios = scenarios[:8]
		} else if o.editor != "both" {
			require(slices.Contains(editors, o.editor), "invalid editor")
			editors = []string{o.editor}
		}
	}
	if o.which != "all" {
		require(slices.Contains(scenarios, o.which), "invalid case")
		scenarios = []string{o.which}
	}
	var reports []object
	for _, editor := range editors {
		for _, name := range scenarios {
			report := object{"case": name, "terminal": editor, "agent": o.agent, "mode": o.mode, "baseline": o.baseline}
			reports = append(reports, report)
			func() {
				f := newFixture(o.bin)
				defer f.stop()
				report["root"] = f.root
				defer func() {
					if err := recover(); err != nil {
						report["error"] = fmt.Sprint(err)
						report["result"] = "fail"
						save(filepath.Join(f.root, "report.json"), report)
						fmt.Println(encoded(object{"failure_report": report}))
					}
				}()
				f.vars["POSTMAN_SMOKE_CASE"] = name
				if recursive {
					o.recursive(f, name, report)
				} else {
					o.notify(f, name, editor, report)
				}
				report["result"] = "pass"
				save(filepath.Join(f.root, "report.json"), report)
			}()
			if o.output != "" {
				save(o.output, object{"result": report["result"], "cases": reports})
			}
			require(report["result"] == "pass", "%s %v: %v", name, report["root"], report["error"])
			fmt.Println(encoded(object{"case": name, "terminal": editor, "result": "pass"}))
			check(os.RemoveAll(str(report, "root")))
		}
	}
}
