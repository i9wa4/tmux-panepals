package workspace

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type namedPeerPane struct {
	id, pid, title string
	window, pane   int
}

// The match flag comes from tmux comparing the validated role with the pane title.
// Keeping arbitrary titles out of the rows preserves the field boundaries.
func namedPeerRolePanes(output, sessionID, role string) ([]namedPeerPane, error) {
	var matches []namedPeerPane
	for _, line := range strings.Split(strings.TrimSuffix(output, "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 7 || fields[0] != sessionID || !nativeID(fields[1], '%') ||
			(fields[2] != "0" && fields[2] != "1") || (fields[3] != "0" && fields[3] != "1") {
			return nil, ErrUnknown
		}
		window, windowErr := strconv.Atoi(fields[5])
		pane, paneErr := strconv.Atoi(fields[6])
		if windowErr != nil || paneErr != nil || window < 0 || pane < 0 {
			return nil, ErrUnknown
		}
		if fields[3] == "1" && fields[4] == "" {
			continue
		}
		if !positivePID(fields[4]) {
			return nil, ErrUnknown
		}
		if fields[2] == "1" && fields[3] == "0" {
			matches = append(matches, namedPeerPane{id: fields[1], pid: fields[4], title: role, window: window, pane: pane})
		}
	}
	return matches, nil
}

func ambiguousPeerRoleBinding(socket, sessionName string, candidates []namedPeerPane) error {
	slices.SortFunc(candidates, func(a, b namedPeerPane) int {
		return cmp.Or(cmp.Compare(a.window, b.window), cmp.Compare(a.pane, b.pane), strings.Compare(a.id, b.id))
	})
	var message strings.Builder
	message.WriteString("ambiguous peer role binding")
	printableSocket := socket != "" && strings.IndexFunc(socket, func(r rune) bool { return !strconv.IsPrint(r) }) == -1
	for _, candidate := range candidates {
		location := fmt.Sprintf("%s:%d.%d", sessionName, candidate.window, candidate.pane)
		fmt.Fprintf(&message, "\n  %s %s title=%s", strconv.Quote(location), strconv.Quote(candidate.id), strconv.Quote(candidate.title))
		if printableSocket && nativeID(candidate.id, '%') {
			fmt.Fprintf(&message, "\n    tmux -S %s select-pane -t %s -T %s",
				shellQuote(socket), shellQuote(candidate.id), shellQuote("unique-title"))
		}
	}
	message.WriteString("\nKeep the intended role pane and give the other matching panes distinct titles.")
	return errors.New(message.String())
}
