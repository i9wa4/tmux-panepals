"""Collect a redacted timeline from only the synthetic interactive launch test."""

import collections
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time

TEST = r"^TestLaunchReturnsToSameInteractiveShell$"
FIXTURE = Path("internal/workspace/tmux_test.go").resolve()
HOME_ANCHOR = 'f := tmuxFixture{socket: filepath.Join(dir, "s"), home: t.TempDir()}'
HOME_MARKER = r'''var f tmuxFixture
	t.Cleanup(func() {
		scope := filepath.Base(filepath.Dir(f.home))
		t.Logf("after_tempdir_removal scope=%s time=%d", scope, time.Now().UnixNano())
	})
	f = tmuxFixture{socket: filepath.Join(dir, "s"), home: t.TempDir()}'''
BEGIN = '\t\t_, _ = tmuxOutput(ctx, f.socket, "kill-server")'
OBSERVE = r'''		server, serverErr := tmuxOutput(ctx, f.socket, "display-message", "-p", "#{pid}")
		panes, panesErr := tmuxOutput(ctx, f.socket, "list-panes", "-a", "-F", "#{pane_pid}")
		discovery := serverErr == nil && panesErr == nil && len(strings.Fields(server)) == 1 && len(strings.Fields(panes)) > 0
		var owned []string
		var ownedPIDs []int
		for _, value := range strings.Fields(server + " " + panes) {
			if pid, err := strconv.Atoi(value); err == nil && pid > 1 {
				owned = append(owned, value)
				ownedPIDs = append(ownedPIDs, pid)
			} else {
				discovery = false
			}
		}
		scope := filepath.Base(filepath.Dir(f.home))
		t.Logf("cleanup_start scope=%s time=%d pids=%s discovery=%t", scope, time.Now().UnixNano(), strings.Join(owned, ","), discovery)
		_, killErr := tmuxOutput(ctx, f.socket, "kill-server")
		t.Logf("shutdown_return scope=%s time=%d error=%t", scope, time.Now().UnixNano(), killErr != nil)
		disposition := "not_requested"
		if os.Getenv("TASK_220_WAIT") == "1" {
			disposition = "deadline"
			if !discovery || killErr != nil {
				disposition = "unknown"
			}
			deadline := time.Now().Add(500 * time.Millisecond)
			for disposition == "deadline" && time.Now().Before(deadline) {
				live := false
				for _, pid := range ownedPIDs {
					switch processLiveness(pid) {
					case Alive:
						live = true
					case Unknown:
						disposition = "unknown"
					}
				}
				if disposition == "deadline" && !live {
					disposition = "quiescent_observed"
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
		t.Logf("before_tempdir_removal scope=%s time=%d wait=%s", scope, time.Now().UnixNano(), disposition)'''
EVENT = re.compile(r"^(\d+\.\d+)\s+([a-z0-9_]+)\((.*)\)\s+=\s+(.*)$")
PROCESS = re.compile(r'^(\d+\.\d+) (?:\+\+\+ (?:exited|killed) |--- SIG)')
CREATE = re.compile(r"\b(?:O_CREAT|O_TRUNC|O_WRONLY|O_RDWR)\b")
FIXTURE_SCOPE = re.compile(r"TestLaunchReturnsToSameInteractiveShell(bash|zsh)(\d+)")
FIXTURE_PATH = re.compile(FIXTURE_SCOPE.pattern + r'(?=[/>\s"])')
KNOWN_FILE = re.compile(r'(?:^|[/"])((?:%[0-9]+\.(?:proof|starts))|history|\.bash_history|running)(?:["<>/]|$)')
MARKER = re.compile(
    r"(cleanup_start|shutdown_return|before_tempdir_removal|after_tempdir_removal) scope=(\S+) time=(\d+)"
    r"(?: pids=([\d,]*) discovery=(true|false)| error=(true|false)| wait=(not_requested|quiescent_observed|deadline|unknown))?"
)
RMDIR = re.compile(r'^"([^"]+)"$')
UNLINKAT_DIR = re.compile(r'^(?:AT_FDCWD|\d+<([^>]+)>),\s*"([^"]+)",\s*AT_REMOVEDIR$')
GO_REMOVE_ERROR = re.compile(r'(?:unlinkat|rmdir|remove) (/.+): directory not empty$')
MAX_CLI_BYTES = 2_000_000
MAX_TRACE_BYTES = 64_000_000
MAX_TRACE_FILES = 3_000
SELECTED_FILE_OPS = {
    "openat", "openat2", "creat", "mkdir", "mkdirat", "rename", "renameat",
    "renameat2", "unlink", "unlinkat", "rmdir",
}
TRACED_SYSCALLS = SELECTED_FILE_OPS | {"close", "execve", "exit", "exit_group", "write", "writev", "pwrite64"}
MUTATION_OPS = {"openat", "openat2", "creat", "mkdir", "mkdirat", "rename", "renameat", "renameat2", "write", "writev", "pwrite64"}


class DiagnosticError(Exception):
    """An error category safe to print in the public job log."""


def compile_test(root: Path, instrument: bool) -> Path:
    binary = root / ("observed.test" if instrument else "original.test")
    flags = []
    if instrument:
        text = FIXTURE.read_text()
        if text.count(BEGIN) != 1 or text.count(HOME_ANCHOR) != 1:
            raise DiagnosticError("fixture_cleanup_anchor_changed")
        override = root / "tmux_test.go"
        override.write_text(text.replace(BEGIN, OBSERVE).replace(HOME_ANCHOR, HOME_MARKER))
        overlay = root / "overlay.json"
        overlay.write_text(json.dumps({"Replace": {str(FIXTURE): str(override)}}))
        flags = ["-overlay", str(overlay)]
    result = subprocess.run(
        ["go", "test", "-c", *flags, "-o", str(binary), "./internal/workspace"],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=180,
    )
    if result.returncode:
        raise DiagnosticError("compile_observed_failed" if instrument else "compile_baseline_failed")
    return binary


def case_name(value: str):
    match = FIXTURE_PATH.search(value + " ")
    return f"{match[1]}-{match[2]}" if match else None


def normalized_home(value: str):
    """Accept only the direct 001 directory of a known fixture case."""
    path = Path(os.path.normpath(value))
    if path.is_absolute() and path.name == "001" and FIXTURE_SCOPE.fullmatch(path.parent.name):
        return str(path)
    return None


def removed_home(call: str, args: str):
    if call == "rmdir":
        match = RMDIR.fullmatch(args)
        return normalized_home(match[1]) if match else None
    if call == "unlinkat":
        match = UNLINKAT_DIR.fullmatch(args)
        if match:
            directory, target = match.groups()
            if target.startswith("/") or directory:
                return normalized_home(os.path.join(directory or "", target))
    return None


def events_from(path: Path, retained_bytes: int):
    pid = int(path.suffix[1:])
    tracked_fds = {}
    with path.open("rb") as lines:
        if os.fstat(lines.fileno()).st_size != retained_bytes:
            raise DiagnosticError("trace_changed_after_final_check")
        remaining = retained_bytes
        while remaining:
            raw = lines.readline(remaining)
            if not raw:
                raise DiagnosticError("trace_changed_after_final_check")
            remaining -= len(raw)
            line = raw.decode(errors="replace")
            event = EVENT.match(line)
            if event:
                seconds, call, args, outcome = event.groups()
                elapsed = re.search(r" <(\d+\.\d+)>$", outcome)
                duration = f" elapsed_seconds={elapsed[1]}" if elapsed else ""
                if call in {"write", "writev", "pwrite64", "close"}:
                    raw_fd = re.match(r"(?:0x[0-9a-f]+|\d+)", args)
                    if raw_fd:
                        fd = int(raw_fd[0], 0)
                        record = tracked_fds.get(fd)
                        if call == "close":
                            tracked_fds.pop(fd, None)
                        elif record:
                            case, target = record
                            size = int(outcome.split()[0], 0)
                            yield float(seconds), case, pid, f"op={call} target={target} bytes={size}{duration}", None
                if call == "execve":
                    match = re.match(r'"[^"]*/(tmux|bash|zsh|sleep|sh)"', args)
                    if match:
                        yield float(seconds), None, pid, f"exec={match[1]}", None
                case = case_name(args)
                if call in SELECTED_FILE_OPS and case:
                    if call in {"openat", "openat2"} and not CREATE.search(args):
                        continue
                    name = KNOWN_FILE.search(args)
                    target = name[1] if name else "fixture-entry"
                    returned = re.match(r"-?\d+", outcome)
                    if not returned:
                        continue
                    errno = re.search(r"^\s*-1\s+(E[A-Z0-9]+)\b", outcome)
                    result = errno[1] if errno else returned[0]
                    if call in {"openat", "openat2", "creat"} and int(returned[0]) >= 0:
                        tracked_fds[int(returned[0])] = (case, target)
                    removed = removed_home(call, args)
                    if not name and removed:
                        target = "fixture-home"
                    yield float(seconds), case, pid, f"op={call} target={target} result={result}{duration}", removed if result == "ENOTEMPTY" else None
            else:
                process = PROCESS.match(line)
                if process and "+++" in line:
                    yield float(process[1]), None, pid, "exit", None


def trace_timeline(lane, traces, markers, case_pids, go_failures, unkeyed_failures):
    per_case = collections.defaultdict(lambda: collections.deque(maxlen=32))
    loss = collections.Counter()
    failure_rows = {}
    trace_failures = collections.Counter()
    matched = set()
    case_actors = collections.defaultdict(set)
    unrelated_events = collections.defaultdict(lambda: collections.deque(maxlen=4))
    interval_writes = collections.defaultdict(lambda: collections.deque(maxlen=16))
    for trace, size in traces:
        for stamp, case, pid, event, failed in events_from(trace, size):
            if case is None:
                unrelated_events[pid].append((stamp, pid, event))
                continue
            if case not in markers:
                loss["missing_case_markers"] += 1
                continue
            case_actors[case].add(pid)
            if len(per_case[case]) == per_case[case].maxlen:
                loss["case_events_discarded"] += 1
            row = (stamp, pid, event)
            per_case[case].append(row)
            if case in go_failures:
                start, end = (
                    markers[case][phase][0] / 1e9
                    for phase in ("cleanup_start", "after_tempdir_removal")
                )
                operation = event.partition(" ")[0].removeprefix("op=")
                if start <= stamp <= end and operation in MUTATION_OPS:
                    if len(interval_writes[case]) == interval_writes[case].maxlen:
                        loss["cleanup_interval_mutations_discarded"] += 1
                    interval_writes[case].append(row)
            if failed:
                trace_failures[case] += 1
                before, after = (
                    markers[case][phase][0] / 1e9
                    for phase in ("before_tempdir_removal", "after_tempdir_removal")
                )
                if failed in go_failures.get(case, ()) and before <= stamp <= after:
                    matched.add(case)
                    failure_rows.setdefault(case, row)

    written = 0
    for case, (stamp, pid, event) in sorted(failure_rows.items()):
        print(f"lane={lane} case={case} time={stamp:.6f} pid={pid} {event} matched_go_cleanup=true")
        written += 1
    reserved_writes = collections.defaultdict(set)
    for case in sorted(interval_writes):
        for stamp, pid, event in sorted(interval_writes[case]):
            if written >= 48:
                loss["cleanup_interval_public_rows_discarded"] += 1
                continue
            row = (stamp, pid, event)
            reserved_writes[case].add(row)
            print(f"lane={lane} case={case} time={stamp:.6f} pid={pid} {event} cleanup_interval_mutation=true")
            written += 1
    for case in sorted(markers, key=lambda key: (key not in matched, key)):
        stages = markers[case]
        print(f"lane={lane} case={case} go_cleanup_failure={case in go_failures} " +
              " ".join(stages[key][1] for key in stages))
        actors = case_actors[case] | case_pids[case]
        rows = set(per_case[case])
        for pid in actors:
            rows.update(unrelated_events.get(pid, []))
        for stamp, pid, event in sorted(rows):
            row = (stamp, pid, event)
            if row == failure_rows.get(case) or row in reserved_writes[case]:
                continue
            if written >= 48:
                loss["public_output_discarded"] += 1
                continue
            print(f"lane={lane} case={case} time={stamp:.6f} pid={pid} {event}")
            written += 1
    incomplete = len(go_failures.keys() - matched) + unkeyed_failures
    print(
        f"lane={lane} traced_processes={len(traces)} trace_home_failures={sum(trace_failures.values())} "
        f"matched_failure_cases={len(matched)} incomplete_failure_attribution={incomplete} "
        f"matched_case_rows_retained={len(failure_rows)} "
        f"matched_mutation_evidence_cases={len(matched & interval_writes.keys())} "
        f"truncation={dict(loss)}", flush=True,
    )


def checked_collection(lane_root, stdout, lane, phase):
    files = []
    size = 0
    for trace in lane_root.glob("trace.*"):
        trace_size = trace.stat().st_size
        size += trace_size
        files.append((trace, trace_size))
        if len(files) > MAX_TRACE_FILES or size > MAX_TRACE_BYTES:
            print(f"lane={lane} evidence_incomplete=trace_collection_limit phase={phase} "
                  f"observed_trace_files={len(files)} observed_trace_bytes={size}", flush=True)
            raise DiagnosticError("trace_collection_limit")
    fixture_size = stdout.stat().st_size
    if fixture_size > MAX_CLI_BYTES:
        print(f"lane={lane} evidence_incomplete=fixture_output_limit phase={phase} "
              f"observed_fixture_bytes={fixture_size}", flush=True)
        raise DiagnosticError("fixture_output_limit")
    return fixture_size, files


def run_bounded(command, env, lane_root, lane):
    stdout = lane_root / "fixture.log"
    deadline = time.monotonic() + 210
    with stdout.open("xb") as destination:
        process = subprocess.Popen(
            command, env=env, stdout=destination, stderr=subprocess.STDOUT, start_new_session=True,
        )
        try:
            # Running thresholds are sampled. The final checks cover exit writes.
            while process.poll() is None:
                checked_collection(lane_root, stdout, lane, "sample")
                if time.monotonic() >= deadline:
                    print(f"lane={lane} evidence_incomplete=process_deadline", flush=True)
                    raise DiagnosticError("process_deadline")
                time.sleep(0.05)
        finally:
            try:
                if process.poll() is None:
                    os.killpg(process.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            finally:
                process.wait()
    size, traces = checked_collection(lane_root, stdout, lane, "final")
    with stdout.open("rb") as captured:
        output = captured.read(size + 1)
        if len(output) != size:
            raise DiagnosticError("fixture_output_changed_after_final_check")
        return process.returncode, output.decode(errors="replace"), traces


def execute_lane(lane_root: Path, binary: Path, lane: str, count: int):
    for name in ("tmp", "home", "config", "data", "cache", "state"):
        (lane_root / name).mkdir()
    env = {key: os.environ[key] for key in ("PATH", "LANG", "LC_ALL", "TZ") if key in os.environ}
    env.update(
        TMPDIR=str(lane_root / "tmp"),
        HOME=str(lane_root / "home"),
        XDG_CONFIG_HOME=str(lane_root / "config"),
        XDG_DATA_HOME=str(lane_root / "data"),
        XDG_CACHE_HOME=str(lane_root / "cache"),
        XDG_STATE_HOME=str(lane_root / "state"),
        TASK_220_WAIT="1" if lane.startswith("wait-") else "0",
        TERM="xterm",
    )
    command = [str(binary), "-test.run", TEST, "-test.count", str(count), "-test.v", "-test.timeout=180s"]
    if lane != "baseline":
        command = [
            shutil.which("strace"), "--kill-on-exit", "-ff", "-ttt", "-T", "-y", "-q", "-s", "384",
            "-o", str(lane_root / "trace"),
            "-e", "trace=" + ",".join(sorted(TRACED_SYSCALLS)),
            "-e", "raw=write,writev,pwrite64",
            *command,
        ]
    returncode, output, traces = run_bounded(command, env, lane_root, lane)
    markers = collections.defaultdict(dict)
    case_pids = collections.defaultdict(set)
    totals = collections.Counter(
        f"{shell}_{result}"
        for result, shell in re.findall(r"--- (PASS|FAIL|SKIP): TestLaunchReturnsToSameInteractiveShell/(bash|zsh)", output)
    )
    go_failures = collections.defaultdict(set)
    unkeyed_failures = 0
    for line in output.splitlines():
        if "TempDir RemoveAll cleanup" in line and "directory not empty" in line:
            failure = GO_REMOVE_ERROR.search(line)
            path = normalized_home(failure[1]) if failure else None
            if path:
                go_failures[case_name(path)].add(path)
            else:
                unkeyed_failures += 1
        marker = MARKER.search(line)
        if marker:
            phase, path, stamp, pids, discovery, error, disposition = marker.groups()
            case = case_name(path)
            if not case or phase in markers[case]:
                raise DiagnosticError("invalid_or_duplicate_case_marker")
            item = f"{phase}={stamp}"
            if pids:
                case_pids[case].update(map(int, pids.split(",")))
                item += f" owned_pids={pids}"
            if discovery:
                item += f" discovery={discovery}"
            if error:
                item += f" kill_error={error}"
            if disposition:
                item += f" wait={disposition}"
            markers[case][phase] = (int(stamp), item)
    print(f"lane={lane} exit={returncode} tests={dict(totals)} go_cleanup_enotempty={len(go_failures)+unkeyed_failures}", flush=True)
    if any(sum(totals[f"{shell}_{status}"] for status in ("PASS", "FAIL")) != count for shell in ("bash", "zsh")):
        raise DiagnosticError(f"{lane}_fixture_cases_missing")
    if lane != "baseline":
        expected_stages = {"cleanup_start", "shutdown_return", "before_tempdir_removal", "after_tempdir_removal"}
        if (not traces or len(markers) != count * 2 or
                any(set(stages) != expected_stages for stages in markers.values())):
            raise DiagnosticError(f"{lane}_trace_or_case_markers_missing")
        trace_timeline(lane, traces, markers, case_pids, go_failures, unkeyed_failures)
    return returncode


def main():
    if sys.platform != "linux" or shutil.which("strace") is None:
        raise DiagnosticError("linux_strace_required")
    with tempfile.TemporaryDirectory(prefix="task-220-") as tmp:
        root = Path(tmp)
        original = compile_test(root, False)
        instrumented = compile_test(root, True)
        codes = {}
        lanes = [("baseline", original, 24)]
        lanes += [(f"{lane}-{batch}", instrumented, 8)
                  for lane in ("observe", "wait") for batch in range(1, 4)]
        for lane, binary, count in lanes:
            # Keep the same case count while retiring trace files between batches.
            with tempfile.TemporaryDirectory(prefix=f"{lane}-", dir=root) as directory:
                codes[lane] = execute_lane(Path(directory), binary, lane, count)
        print(f"lane_exit_codes={codes}", flush=True)
        sys.exit(int(any(codes.values())))


if __name__ == "__main__":
    try:
        main()
    except DiagnosticError as error:
        print(f"diagnostic_failure={error}", flush=True)
        sys.exit(2)
    except subprocess.TimeoutExpired:
        print("diagnostic_failure=process_deadline", flush=True)
        sys.exit(2)
    except Exception:
        print("diagnostic_failure=unexpected_local_error", flush=True)
        sys.exit(2)
