package workspace

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSkillClaimAndReload(t *testing.T) {
	m := mailFixture(t)
	m.Context = func(_ context.Context, _ Snapshot, _ Message) (*ArchiveContext, error) {
		a := NewArchiveContext("header", 6)
		a.Skills = "first,second"
		return a, nil
	}
	rt := mailRuntime("peer")
	msg := sendMail(t, m)
	run := func(_ *os.Root, _ Binding, _ Claimed) error { return nil }
	if err := m.WithSkillClaim(t.Context(), rt, msg.ID, run); err == nil {
		t.Fatal("accepted unread")
	}
	claim, err := m.Claim(t.Context(), rt, "")
	if err != nil || claim == nil {
		t.Fatal(err)
	}
	if err := m.WithSkillClaim(t.Context(), mailRuntime("worker"), msg.ID, run); err == nil {
		t.Fatal("accepted another role")
	}
	err = m.WithSkillClaim(t.Context(), rt, msg.ID, func(dir *os.Root, b Binding, c Claimed) error {
		if c.Path != claim.Path || c.Message.Context.Skills != "first,second" {
			t.Fatal(c)
		}
		var buf bytes.Buffer
		names := strings.Split(c.Message.Context.Skills, ",")
		now := time.Now()
		version := "1"
		read := func(name string) ([]byte, error) { return []byte(name + "-" + version), nil }
		step := func(id string, min int, out io.Writer, want string) {
			t.Helper()
			next, e := AdvanceSkills(dir, b, id, names, 15*time.Minute, now.Add(time.Duration(min)*time.Minute), read, out)
			if e != nil || next != want {
				t.Fatalf("minute %d: %q, %v", min, next, e)
			}
		}
		step(msg.ID, 0, nil, "first")
		if _, e := AdvanceSkills(dir, b, msg.ID, names, 0, now, read, brokenSkillOutput{}); e == nil {
			t.Fatal("forgot output failure")
		}
		step(msg.ID, 0, &buf, "second")
		if !strings.Contains(buf.String(), "first-1") || strings.Contains(buf.String(), "second") {
			t.Fatal(buf.String())
		}
		step(msg.ID, 1, &buf, "")
		buf.Reset()
		step(msg.ID, 2, &buf, "")
		if buf.Len() != 0 {
			t.Fatal("repeated completed claim")
		}
		other := "m-00000000000000000000000000000002"
		step(other, 14, nil, "")
		step(other, 15, nil, "first")
		step(other, 15, &buf, "")
		version = "2"
		step(other, 15, nil, "first")
		version = "1"
		b.PanePID = "replaced"
		step(other, 15, nil, "first")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type brokenSkillOutput struct{}

func (brokenSkillOutput) Write([]byte) (int, error) { return 0, errors.New("closed") }
