package mesh

// Durable audit log: append-only JSONL in the node state directory with
// size-based rotation. Every security-relevant action — leases, tunnels,
// ESP jobs, pairing, sharing, probes, ACL denials — appends one record, so
// the operator can answer who did what and when after a restart. The log is
// local-only: it never leaves the machine and is read through the local API
// or `anyusb audit`.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anmh1205/anyusb/agent/platform"
)

const (
	auditFileName     = "audit.jsonl"
	auditMaxBytes     = 5 << 20
	auditMaxBackups   = 2
	auditDefaultLimit = 100
	auditMaxLimit     = 1000
	auditDetailLimit  = 300
)

// AuditRecord is one line of the durable audit log.
type AuditRecord struct {
	Time      time.Time `json:"ts"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Device    string    `json:"device,omitempty"`
	Mode      string    `json:"mode,omitempty"`
	Result    string    `json:"result"`
	Detail    string    `json:"detail,omitempty"`
	RequestID string    `json:"request_id,omitempty"`
}

// AuditFilter narrows an audit query. Zero values match everything.
type AuditFilter struct {
	Since  time.Time
	Actor  string
	Device string
	Action string
	Limit  int
}

type auditLog struct {
	mu         sync.Mutex
	dir        string
	maxBytes   int64
	maxBackups int
	now        func() time.Time
}

func newAuditLog(dir string) *auditLog {
	return &auditLog{dir: dir, maxBytes: auditMaxBytes, maxBackups: auditMaxBackups, now: time.Now}
}

func (l *auditLog) path() string { return filepath.Join(l.dir, auditFileName) }

func (l *auditLog) backupPath(index int) string {
	return fmt.Sprintf("%s.%d", l.path(), index)
}

// record appends one JSON line and syncs it to disk. The file is opened per
// record so no handle outlives the write (Windows cannot delete a directory
// holding an open file, and rotation renames the file under the lock). A
// record larger than the rotation threshold is still written (never dropped)
// after rotating.
func (l *auditLog) record(entry AuditRecord) error {
	if entry.Time.IsZero() {
		entry.Time = l.now().UTC()
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	line = append(line, '\n')
	l.mu.Lock()
	defer l.mu.Unlock()
	var size int64
	if info, statErr := os.Stat(l.path()); statErr == nil {
		size = info.Size()
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return statErr
	}
	if size > 0 && size+int64(len(line)) > l.maxBytes {
		if err := l.rotateLocked(); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(l.path(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(line); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func (l *auditLog) rotateLocked() error {
	if l.maxBackups > 0 {
		_ = os.Remove(l.backupPath(l.maxBackups))
		for index := l.maxBackups - 1; index >= 1; index-- {
			if err := os.Rename(l.backupPath(index), l.backupPath(index+1)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if err := os.Rename(l.path(), l.backupPath(1)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else if err := os.Remove(l.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// query reads the rotated files oldest-first, filters, and returns the last
// Limit matching records in chronological order.
func (l *auditLog) query(filter AuditFilter) ([]AuditRecord, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = auditDefaultLimit
	}
	if limit > auditMaxLimit {
		limit = auditMaxLimit
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	var paths []string
	for index := l.maxBackups; index >= 1; index-- {
		paths = append(paths, l.backupPath(index))
	}
	paths = append(paths, l.path())
	records := make([]AuditRecord, 0, limit)
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}
			var entry AuditRecord
			if json.Unmarshal([]byte(line), &entry) != nil {
				// A torn line from a crash must not hide the rest of the log.
				continue
			}
			if !auditMatches(entry, filter) {
				continue
			}
			records = append(records, entry)
			if len(records) > limit {
				records = records[len(records)-limit:]
			}
		}
		scanErr := scanner.Err()
		file.Close()
		if scanErr != nil {
			return nil, scanErr
		}
	}
	return records, nil
}

func auditMatches(entry AuditRecord, filter AuditFilter) bool {
	if !filter.Since.IsZero() && entry.Time.Before(filter.Since) {
		return false
	}
	if filter.Actor != "" && entry.Actor != filter.Actor {
		return false
	}
	if filter.Device != "" && entry.Device != filter.Device {
		return false
	}
	if filter.Action != "" && entry.Action != filter.Action && !strings.HasPrefix(entry.Action, filter.Action+".") {
		return false
	}
	return true
}

// auditRecord appends one record to the node's audit log. Audit failures are
// logged and never fail the operation being audited.
func (n *Node) auditRecord(entry AuditRecord) {
	if n.audit == nil {
		return
	}
	if entry.Time.IsZero() {
		entry.Time = time.Now().UTC()
	}
	if entry.Actor == "" {
		entry.Actor = "local"
	}
	if entry.Result == "" {
		entry.Result = "ok"
	}
	if len(entry.Detail) > auditDetailLimit {
		entry.Detail = entry.Detail[:auditDetailLimit]
	}
	if err := n.audit.record(entry); err != nil {
		log.Printf("audit log: %v", err)
	}
}

// auditResult maps an operation error to the audit result vocabulary.
func auditResult(err error) string {
	if err == nil {
		return "ok"
	}
	if failureCode(err) == "acl_denied" {
		return "denied"
	}
	var remote httpFailure
	if errors.As(err, &remote) && (remote.Status == http.StatusForbidden || remote.Status == http.StatusUnauthorized || remote.Status == http.StatusBadRequest) {
		return "denied"
	}
	switch failureCode(err) {
	case "risk_required", "policy_blocked", "force_release_cooldown":
		return "denied"
	}
	if errors.Is(err, platform.ErrInvalid) {
		return "denied"
	}
	return "error"
}

func auditDetail(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (n *Node) auditQuery(values url.Values) ([]AuditRecord, error) {
	filter := AuditFilter{
		Actor:  values.Get("actor"),
		Device: values.Get("device"),
		Action: values.Get("action"),
	}
	if filter.Actor == "" {
		filter.Actor = values.Get("peer")
	}
	if raw := strings.TrimSpace(values.Get("since")); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			filter.Since = parsed
		} else if duration, durationErr := time.ParseDuration(raw); durationErr == nil && duration > 0 {
			filter.Since = time.Now().Add(-duration)
		} else {
			return nil, fmt.Errorf("%w: since must be RFC 3339 or a positive duration such as 24h", platform.ErrInvalid)
		}
	}
	if raw := strings.TrimSpace(values.Get("limit")); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 {
			return nil, fmt.Errorf("%w: limit must be a positive integer", platform.ErrInvalid)
		}
		filter.Limit = limit
	}
	if n.audit == nil {
		return []AuditRecord{}, nil
	}
	records, err := n.audit.query(filter)
	if err != nil {
		return nil, err
	}
	if records == nil {
		records = []AuditRecord{}
	}
	return records, nil
}
