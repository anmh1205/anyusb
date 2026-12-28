package mesh

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuditLogPersistsAndQueries(t *testing.T) {
	dir := t.TempDir()
	log := newAuditLog(dir)
	base := time.Date(2026, 12, 28, 3, 0, 0, 0, time.UTC)
	for i := 0; i < 12; i++ {
		entry := AuditRecord{Time: base.Add(time.Duration(i) * time.Minute), Actor: "peer-a", Action: "lease.acquire", Device: "board", Mode: "usbip", Result: "ok"}
		if i%3 == 0 {
			entry.Actor, entry.Action, entry.Device = "local", "share.enable", "board"
		}
		if i == 5 {
			entry.Actor, entry.Action, entry.Device, entry.Result = "peer-b", "acl.denied", "other", "denied"
		}
		if err := log.record(entry); err != nil {
			t.Fatal(err)
		}
	}
	// A torn line from a crash must not hide the rest of the log.
	file, err := os.OpenFile(filepath.Join(dir, auditFileName), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("{\"ts\":\"2026-12-28T03:05:00Z\",\"actor\":\"peer-a\",\"act\n"); err != nil {
		t.Fatal(err)
	}
	file.Close()

	reopened := newAuditLog(dir)
	all, err := reopened.query(AuditFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 12 {
		t.Fatalf("records = %d, want 12", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i].Time.Before(all[i-1].Time) {
			t.Fatalf("records are not chronological at %d: %s before %s", i, all[i].Time, all[i-1].Time)
		}
	}
	filtered, err := reopened.query(AuditFilter{Actor: "peer-a", Action: "lease", Device: "board", Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 7 {
		t.Fatalf("filtered records = %d, want 7", len(filtered))
	}
	for _, entry := range filtered {
		if entry.Actor != "peer-a" || entry.Action != "lease.acquire" || entry.Device != "board" {
			t.Fatalf("filter leaked %+v", entry)
		}
	}
	denied, err := reopened.query(AuditFilter{Action: "acl.denied", Limit: 100})
	if err != nil || len(denied) != 1 || denied[0].Actor != "peer-b" || denied[0].Result != "denied" {
		t.Fatalf("denied records = %+v, %v", denied, err)
	}
	limited, err := reopened.query(AuditFilter{Limit: 3})
	if err != nil || len(limited) != 3 {
		t.Fatalf("limited records = %d, %v", len(limited), err)
	}
	if !limited[2].Time.Equal(base.Add(11*time.Minute)) || !limited[0].Time.Equal(base.Add(9*time.Minute)) {
		t.Fatalf("limit did not keep the newest records: %+v", limited)
	}
	since, err := reopened.query(AuditFilter{Since: base.Add(9 * time.Minute), Limit: 100})
	if err != nil || len(since) != 3 {
		t.Fatalf("since records = %d, %v", len(since), err)
	}
}

func TestAuditLogRotatesAndBoundsFiles(t *testing.T) {
	dir := t.TempDir()
	log := newAuditLog(dir)
	log.maxBytes = 320
	log.maxBackups = 2
	base := time.Date(2026, 12, 28, 4, 0, 0, 0, time.UTC)
	for i := 0; i < 20; i++ {
		entry := AuditRecord{Time: base.Add(time.Duration(i) * time.Second), Actor: "peer-a", Action: "lease.acquire", Device: "board", Mode: "usbip", Result: "ok", Detail: strings.Repeat("d", 60)}
		if err := log.record(entry); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{auditFileName, auditFileName + ".1", auditFileName + ".2"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Size() == 0 {
			t.Fatalf("%s missing or empty: %v", name, err)
		}
		if info.Size() > log.maxBytes {
			t.Fatalf("%s size %d exceeds rotation threshold %d", name, info.Size(), log.maxBytes)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, auditFileName+".3")); !os.IsNotExist(err) {
		t.Fatalf("rotation kept more than maxBackups: %v", err)
	}
	records, err := log.query(AuditFilter{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 || len(records) >= 20 {
		t.Fatalf("rotated log kept %d records, want a bounded tail", len(records))
	}
	if !records[len(records)-1].Time.Equal(base.Add(19 * time.Second)) {
		t.Fatalf("newest record missing after rotation: %+v", records[len(records)-1])
	}
	for i := 1; i < len(records); i++ {
		if records[i].Time.Before(records[i-1].Time) {
			t.Fatalf("rotated records out of order at %d", i)
		}
	}
}

func TestAuditResultVocabulary(t *testing.T) {
	if got := auditResult(nil); got != "ok" {
		t.Fatalf("nil result = %q", got)
	}
	if got := auditResult(failure(http.StatusForbidden, "no")); got != "denied" {
		t.Fatalf("forbidden result = %q", got)
	}
	if got := auditResult(withFailureCode("acl_denied", failure(http.StatusForbidden, "no"))); got != "denied" {
		t.Fatalf("acl result = %q", got)
	}
	if got := auditResult(failure(http.StatusInternalServerError, "boom")); got != "error" {
		t.Fatalf("server error result = %q", got)
	}
}

func TestAuditRecordsLeaseLifecycleAndLocalAPI(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	hostAdapter := &policyAdapter{devices: map[string]platformDevice{
		"board-a": {ID: "board-a", BusID: "1-4", VendorID: "303a", ProductID: "1001", Serial: "lab-a", Incarnation: "first"},
	}}
	host, address := nodeForTest(t, ctx, hostAdapter, "127.0.0.1:3240")
	client, _ := nodeForTest(t, ctx, &policyAdapter{}, "127.0.0.1:3240")
	handler := host.LocalHandler()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, "/v1/mesh/shares/board-a", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("share status = %d: %s", recorder.Code, recorder.Body.String())
	}
	invite, err := host.newInvite()
	if err != nil {
		t.Fatal(err)
	}
	peer, err := client.pair(ctx, address, invite.Code)
	if err != nil {
		t.Fatal(err)
	}
	peerClient := client.peerClient(host.id)
	defer peerClient.CloseIdleConnections()
	lease, err := call[Lease](ctx, peerClient, http.MethodPost, address, "/v1/leases", struct {
		Device string `json:"device"`
	}{"board-a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := call[struct{}](ctx, peerClient, http.MethodDelete, address, "/v1/leases/"+lease.ID, nil); err != nil {
		t.Fatal(err)
	}

	records, err := host.auditQuery(nil)
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]AuditRecord{}
	for _, record := range records {
		actions[record.Action] = record
	}
	for _, want := range []string{"share.enable", "pair.complete", "lease.acquire", "lease.release"} {
		if _, ok := actions[want]; !ok {
			t.Fatalf("audit log missing %q: %+v", want, records)
		}
	}
	if got := actions["lease.acquire"]; got.Actor != client.id || got.Device != "board-a" || got.Mode != "usbip" || got.Result != "ok" || got.RequestID != lease.ID {
		t.Fatalf("lease.acquire record = %+v", got)
	}
	if got := actions["pair.complete"]; got.Actor != client.id || got.Result != "ok" {
		t.Fatalf("pair.complete record = %+v", got)
	}

	// Local API: query with filters and reject a malformed since value.
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/mesh/audit?action=lease&limit=10", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("audit API status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var listed []AuditRecord
	if err := json.Unmarshal(recorder.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].Action != "lease.acquire" || listed[1].Action != "lease.release" {
		t.Fatalf("audit API records = %+v", listed)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/mesh/audit?since=yesterday", nil))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("malformed since status = %d", recorder.Code)
	}
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/v1/mesh/audit?since=24h&peer="+client.id, nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("since duration status = %d: %s", recorder.Code, recorder.Body.String())
	}
	var peerRecords []AuditRecord
	if err := json.Unmarshal(recorder.Body.Bytes(), &peerRecords); err != nil || len(peerRecords) != 3 {
		t.Fatalf("peer-filtered records = %+v, %v", peerRecords, err)
	}
	_ = peer
}
