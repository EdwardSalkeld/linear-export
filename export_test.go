package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file::memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	if err := db.AutoMigrate(&LinearIssue{}); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db
}

func TestIssueToRow(t *testing.T) {
	issue := Issue{
		ID:          "BN-1",
		Title:       "Test",
		Status:      "Done",
		Project:     "Proj",
		Cycle:       "Cycle 1",
		Description: "desc",
		Labels:      []string{"bug", "feature"},
		Comments:    []Comment{{Body: "hi", User: "u", CreatedAt: time.Unix(0, 0).UTC()}},
		History:     []HistoryEntry{{Actor: "u", Date: time.Unix(0, 0).UTC(), From: "Todo", To: "Done"}},
		CreatedAt:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	row, err := issueToRow(issue, now)
	if err != nil {
		t.Fatalf("issueToRow: %v", err)
	}

	var labels []string
	if err := json.Unmarshal(row.Labels, &labels); err != nil {
		t.Fatalf("labels not valid JSON: %v", err)
	}
	if len(labels) != 2 || labels[0] != "bug" {
		t.Errorf("unexpected labels: %v", labels)
	}

	var comments []Comment
	if err := json.Unmarshal(row.Comments, &comments); err != nil {
		t.Fatalf("comments not valid JSON: %v", err)
	}
	if len(comments) != 1 || comments[0].Body != "hi" {
		t.Errorf("unexpected comments: %v", comments)
	}

	if !row.IssueCreatedAt.Equal(issue.CreatedAt) {
		t.Errorf("created_at = %v, want %v", row.IssueCreatedAt, issue.CreatedAt)
	}
	if !row.SyncedAt.Equal(now) {
		t.Errorf("updated_at = %v, want %v", row.SyncedAt, now)
	}
}

func TestUpsertIssuesOnConflict(t *testing.T) {
	db := newTestDB(t)

	if err := upsertIssues(db, []Issue{{ID: "BN-1", Title: "first", Status: "Done"}}); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if err := upsertIssues(db, []Issue{{ID: "BN-1", Title: "second", Status: "Done", Labels: []string{"x"}}}); err != nil {
		t.Fatalf("second upsert: %v", err)
	}

	var rows []LinearIssue
	if err := db.Find(&rows).Error; err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0].Title != "second" {
		t.Errorf("expected updated title 'second', got %q", rows[0].Title)
	}
}

func TestRunExportSingleIssueToDB(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"data": {
				"issue": {
					"id": "d2f3b4c5-a1e6-4b8a-9e0a-1c2d3e4f5a6b",
					"identifier": "TEST-456",
					"title": "Mock Issue",
					"createdAt": "2026-02-01T12:00:00Z",
					"description": "This is a mock issue from a test server.",
					"state": {"name": "Done"},
					"project": {"name": "Test Project"},
					"labels": {"nodes": [{"name": "mock"}]},
					"cycle": {"name": "Mock Cycle"},
					"comments": {"nodes": []},
					"history": {"nodes": []}
				}
			}
		}`))
	}))
	defer server.Close()

	db := newTestDB(t)
	client := NewClientWithURL("fake-api-key", server.URL)

	if err := runExport(context.Background(), client, db, "TEST-456"); err != nil {
		t.Fatalf("runExport: %v", err)
	}

	var row LinearIssue
	if err := db.First(&row, "id = ?", "TEST-456").Error; err != nil {
		t.Fatalf("issue not stored: %v", err)
	}
	if row.Title != "Mock Issue" {
		t.Errorf("title = %q, want %q", row.Title, "Mock Issue")
	}

	var labels []string
	if err := json.Unmarshal(row.Labels, &labels); err != nil {
		t.Fatalf("labels not valid JSON: %v", err)
	}
	if len(labels) != 1 || labels[0] != "mock" {
		t.Errorf("unexpected labels: %v", labels)
	}
}
