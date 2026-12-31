package adapter

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/i9wa4/tmux-panepals/internal/config"
)

const (
	heartbeatCaptureLimit     = 60 * 1024
	heartbeatActiveLimit      = 32
	heartbeatOccurrenceLayout = "20060102T150405.000000000Z"
)

var (
	heartbeatOccurrenceID = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}\.[0-9]{9}Z-[A-Z2-7]{26}$`)
	heartbeatBindingKey   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type HeartbeatOccurrence struct {
	Version int    `json:"version"`
	ID      string `json:"id"`
	Binding string `json:"binding"`
	DueAt   string `json:"due_at"`
}

type HeartbeatCapture struct {
	Occurrence HeartbeatOccurrence `json:"occurrence"`
	ObservedAt string              `json:"observed_at"`
	Body       string              `json:"body"`
}

type HeartbeatDisposition string

const (
	HeartbeatAdmitted        HeartbeatDisposition = "admitted"
	HeartbeatHeld            HeartbeatDisposition = "held"
	HeartbeatArchiveTooLarge HeartbeatDisposition = "archive-too-large"
)

func (o HeartbeatOccurrence) Valid() bool {
	due, err := time.Parse(time.RFC3339Nano, o.DueAt)
	return o.Version == 1 && heartbeatOccurrenceID.MatchString(o.ID) &&
		heartbeatBindingKey.MatchString(o.Binding) && err == nil &&
		strings.HasPrefix(o.ID, due.UTC().Format(heartbeatOccurrenceLayout)+"-")
}

func openHeartbeatRecords(root string, create bool) (*os.Root, error) {
	parent, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = parent.Close() }()
	info, err := parent.Stat(".")
	if err != nil || !privateOutboxEntry(info, true) {
		return nil, errors.New("unsafe heartbeat mailbox root")
	}
	return openHeartbeatDirectory(parent, ".heartbeat", create)
}

func openHeartbeatDirectory(parent *os.Root, name string, create bool) (*os.Root, error) {
	if create {
		if err := parent.Mkdir(name, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if err := syncReportBox(parent, "."); err != nil {
			return nil, err
		}
	}
	before, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !privateOutboxEntry(before, true) {
		return nil, errors.New("unsafe heartbeat occurrence directory")
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := dir.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		_ = dir.Close()
		return nil, errors.New("heartbeat occurrence directory changed")
	}
	return dir, nil
}

func heartbeatActiveEntries(active *os.Root) ([]os.DirEntry, error) {
	dir, err := active.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(heartbeatActiveLimit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return entries, nil
}

// BeginHeartbeatOccurrence makes an initialized occurrence visible in the
// bounded active lane before returning the sole collector capability.
func BeginHeartbeatOccurrence(root, binding string, due time.Time) (HeartbeatOccurrence, *os.File, error) {
	o := HeartbeatOccurrence{Version: 1, ID: due.UTC().Format(heartbeatOccurrenceLayout) + "-" + rand.Text(), Binding: binding, DueAt: due.UTC().Format(time.RFC3339Nano)}
	if due.IsZero() || !o.Valid() {
		return HeartbeatOccurrence{}, nil, errors.New("invalid heartbeat occurrence")
	}
	box, err := openHeartbeatRecords(root, true)
	if err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	defer func() { _ = box.Close() }()
	active, err := openHeartbeatDirectory(box, "active", true)
	if err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	defer func() { _ = active.Close() }()
	entries, err := heartbeatActiveEntries(active)
	if err != nil || len(entries) >= heartbeatActiveLimit {
		return HeartbeatOccurrence{}, nil, errors.New("heartbeat active lane is unavailable or full")
	}
	staging, err := openHeartbeatDirectory(box, "staging", true)
	if err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	defer func() { _ = staging.Close() }()
	if err := staging.Mkdir(o.ID, 0o700); err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	defer func() { _ = staging.RemoveAll(o.ID) }()
	entry, err := openHeartbeatDirectory(staging, o.ID, false)
	if err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	defer func() { _ = entry.Close() }()
	if err := writeHeartbeatRecord(entry, "occurrence", o); err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	capture, err := entry.OpenFile("capture", os.O_RDWR|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = capture.Close()
		}
	}()
	if err := syscall.Flock(int(capture.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	if err := errors.Join(json.NewEncoder(capture).Encode(o), capture.Sync(), syncReportBox(entry, ".")); err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	if err := box.Rename(filepath.Join("staging", o.ID), filepath.Join("active", o.ID)); err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	if err := errors.Join(syncReportBox(active, "."), syncReportBox(staging, ".")); err != nil {
		return HeartbeatOccurrence{}, nil, err
	}
	keep = true
	return o, capture, nil
}

func writeHeartbeatRecord(root *os.Root, name string, o HeartbeatOccurrence) error {
	temp := ".record-" + rand.Text()
	record, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }()
	if err := errors.Join(json.NewEncoder(record).Encode(o), record.Sync(), record.Close()); err != nil {
		return err
	}
	if _, err := root.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		return errors.New("heartbeat disposition already exists")
	}
	if err := root.Rename(temp, name); err != nil {
		return err
	}
	return syncReportBox(root, ".")
}

// VerifyHeartbeatCaptureDescriptor checks the occurrence already carried by
// the inherited descriptor before any configured command may run.
func VerifyHeartbeatCaptureDescriptor(file *os.File, o HeartbeatOccurrence) error {
	if file == nil || !o.Valid() {
		return errors.New("invalid heartbeat capture descriptor")
	}
	info, err := file.Stat()
	if err != nil || !privateOutboxEntry(info, false) || info.Size() < 1 || info.Size() > 2048 {
		return errors.New("invalid heartbeat capture descriptor")
	}
	data, err := io.ReadAll(io.NewSectionReader(file, 0, info.Size()))
	var before HeartbeatOccurrence
	if err != nil || len(data) == 0 || data[len(data)-1] != '\n' || json.Unmarshal(data, &before) != nil || before != o {
		return errors.New("heartbeat capture descriptor belongs to a different occurrence")
	}
	return nil
}

// SealHeartbeatCapture writes one complete result through the inherited
// descriptor. It has no access to the native mailbox.
func SealHeartbeatCapture(file *os.File, o HeartbeatOccurrence, body string) error {
	if !validCapturedHeartbeatBody(body) {
		return errors.New("invalid heartbeat capture")
	}
	if err := VerifyHeartbeatCaptureDescriptor(file, o); err != nil {
		return err
	}
	if _, err := file.Seek(0, io.SeekEnd); err != nil {
		return err
	}
	row := HeartbeatCapture{Occurrence: o, ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), Body: body}
	if err := json.NewEncoder(file).Encode(row); err != nil {
		return err
	}
	return file.Sync()
}

func validCapturedHeartbeatBody(body string) bool {
	return body != "" && utf8.ValidString(body) && !strings.ContainsRune(body, 0) && heartbeatResultFits(body, 0)
}

// NextHeartbeatCapture scans one bounded active lane. Terminal records live
// elsewhere. Busy captures stay eligible and incomplete idle ones are held.
func NextHeartbeatCapture(ctx context.Context, root, binding string) (*HeartbeatCapture, error) {
	box, err := openHeartbeatRecords(root, false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = box.Close() }()
	active, err := openHeartbeatDirectory(box, "active", false)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = active.Close() }()
	entries, err := heartbeatActiveEntries(active)
	if err != nil {
		return nil, err
	}
	var earliest *HeartbeatCapture
	var rejected error
	for _, item := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := item.Name()
		if !heartbeatOccurrenceID.MatchString(id) {
			continue
		}
		capture, err := nextHeartbeatEntry(box, active, id, binding)
		rejected = errors.Join(rejected, err)
		if capture != nil && (earliest == nil || capture.Occurrence.ID < earliest.Occurrence.ID) {
			earliest = capture
		}
	}
	if earliest != nil {
		return earliest, nil
	}
	return nil, rejected
}

func nextHeartbeatEntry(box, active *os.Root, id, binding string) (*HeartbeatCapture, error) {
	entry, err := openHeartbeatDirectory(active, id, false)
	if err != nil {
		return nil, err
	}
	defer func() { _ = entry.Close() }()
	occurrence, err := readHeartbeatOccurrence(entry, "occurrence")
	if err != nil || occurrence.ID != id || occurrence.Binding != binding {
		return nil, err
	}
	for _, disposition := range []HeartbeatDisposition{HeartbeatAdmitted, HeartbeatHeld, HeartbeatArchiveTooLarge} {
		terminal, err := readHeartbeatOccurrence(entry, string(disposition))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || terminal != occurrence {
			return nil, errors.New("invalid terminal heartbeat identity")
		}
		return nil, moveHeartbeatEntry(box, active, entry, id, disposition == HeartbeatAdmitted)
	}
	file, err := entry.OpenFile("capture", os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, nil
		}
		return nil, err
	}
	capture, err := readHeartbeatCapture(entry, file, occurrence)
	if err != nil {
		return nil, err
	}
	if capture != nil {
		return capture, nil
	}
	// Only after taking the collector's lock is an incomplete result known
	// to be abandoned. Keep its bytes and identity with terminal evidence.
	if err := writeHeartbeatRecord(entry, string(HeartbeatHeld), occurrence); err != nil {
		return nil, err
	}
	return nil, moveHeartbeatEntry(box, active, entry, id, false)
}

func readHeartbeatOccurrence(entry *os.Root, name string) (HeartbeatOccurrence, error) {
	var occurrence HeartbeatOccurrence
	raw, err := readPrivateOutbox(entry, name, 2048)
	if err != nil {
		return occurrence, err
	}
	if json.Unmarshal(raw, &occurrence) != nil || !occurrence.Valid() {
		return occurrence, errors.New("invalid heartbeat occurrence record")
	}
	return occurrence, nil
}

func readHeartbeatCapture(entry *os.Root, file *os.File, occurrence HeartbeatOccurrence) (*HeartbeatCapture, error) {
	raw, err := readPrivateOutboxFile(entry, "capture", file, heartbeatCaptureLimit)
	if err != nil {
		return nil, err
	}
	header, payload, found := strings.Cut(string(raw), "\n")
	var declared HeartbeatOccurrence
	var row HeartbeatCapture
	if !found || json.Unmarshal([]byte(header), &declared) != nil || declared != occurrence ||
		!strings.HasSuffix(payload, "\n") || json.Unmarshal([]byte(payload), &row) != nil ||
		row.Occurrence != occurrence || !validCapturedHeartbeatBody(row.Body) {
		return nil, nil
	}
	if _, err := time.Parse(time.RFC3339Nano, row.ObservedAt); err != nil {
		return nil, nil
	}
	if err := file.Sync(); err != nil {
		return nil, err
	}
	if !samePrivateFile(entry, "capture", file) {
		return nil, errors.New("heartbeat capture changed")
	}
	return &row, nil
}

// FinishHeartbeatCapture preserves the durable terminal disposition before any
// accepted report bytes can be discarded.
func FinishHeartbeatCapture(root string, row HeartbeatCapture, disposition HeartbeatDisposition) error {
	switch disposition {
	case HeartbeatAdmitted, HeartbeatHeld, HeartbeatArchiveTooLarge:
	default:
		return errors.New("invalid heartbeat disposition")
	}
	box, err := openHeartbeatRecords(root, false)
	if err != nil {
		return err
	}
	defer func() { _ = box.Close() }()
	active, err := openHeartbeatDirectory(box, "active", false)
	if err != nil {
		return err
	}
	defer func() { _ = active.Close() }()
	o := row.Occurrence
	if !o.Valid() {
		return errors.New("invalid heartbeat completion")
	}
	entry, err := openHeartbeatDirectory(active, o.ID, false)
	if err != nil {
		return err
	}
	defer func() { _ = entry.Close() }()
	file, err := entry.OpenFile("capture", os.O_RDWR|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	current, err := readHeartbeatCapture(entry, file, o)
	if err != nil || current == nil || *current != row {
		return errors.New("heartbeat capture changed before completion")
	}
	if err := writeHeartbeatRecord(entry, string(disposition), o); err != nil {
		return err
	}
	return moveHeartbeatEntry(box, active, entry, o.ID, disposition == HeartbeatAdmitted)
}

func moveHeartbeatEntry(box, active, entry *os.Root, id string, admitted bool) error {
	if err := syncReportBox(entry, "."); err != nil {
		return err
	}
	if admitted {
		if err := entry.Remove("capture"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := syncReportBox(entry, "."); err != nil {
			return err
		}
	}
	terminal, err := openHeartbeatDirectory(box, "terminal", true)
	if err != nil {
		return err
	}
	defer func() { _ = terminal.Close() }()
	if _, err := terminal.Lstat(id); !errors.Is(err, os.ErrNotExist) {
		return errors.New("terminal heartbeat occurrence already exists")
	}
	if err := box.Rename(filepath.Join("active", id), filepath.Join("terminal", id)); err != nil {
		return err
	}
	return errors.Join(syncReportBox(terminal, "."), syncReportBox(active, "."))
}

// HeartbeatConfigPath derives the one heartbeat file from the selected default
// team configuration directory.
func HeartbeatConfigPath(teamConfig string) string {
	return filepath.Join(filepath.Dir(teamConfig), config.HeartbeatFilename)
}
