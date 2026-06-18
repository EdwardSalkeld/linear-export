package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"git.sr.ht/~emersion/gqlclient"
	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// defaultOlderThan matches the original flat-file export: only issues created
// more than two weeks ago are exported.
const defaultOlderThan = 2 * 7 * 24 * time.Hour

// LinearIssue is the GORM model for the linear_issues table. The table itself
// is provisioned out of band (the NixOS module on partridge), so this is not
// auto-migrated in production. The nested labels/comments/history are stored as
// jsonb. created_at is the Linear issue's creation time and updated_at is the
// time of the last sync; the field names avoid GORM's automatic CreatedAt /
// UpdatedAt handling so those values are not silently overwritten.
type LinearIssue struct {
	ID             string `gorm:"primaryKey"`
	Title          string
	Status         string
	Project        string
	Cycle          string
	Description    string
	Labels         datatypes.JSON
	Comments       datatypes.JSON
	History        datatypes.JSON
	IssueCreatedAt time.Time `gorm:"column:created_at"`
	SyncedAt       time.Time `gorm:"column:updated_at"`
}

func (LinearIssue) TableName() string {
	return "linear_issues"
}

func runExport(ctx context.Context, client *gqlclient.Client, db *gorm.DB, issueID string) error {
	var issues []Issue
	if issueID != "" {
		issue, err := GetIssue(ctx, client, issueID)
		if err != nil {
			return fmt.Errorf("failed to get issue: %w", err)
		}
		issues = append(issues, issue)
	} else {
		var err error
		issues, err = GetIssues(ctx, client, defaultOlderThan)
		if err != nil {
			return fmt.Errorf("failed to get issues: %w", err)
		}
	}

	return upsertIssues(db, issues)
}

func upsertIssues(db *gorm.DB, issues []Issue) error {
	if len(issues) == 0 {
		fmt.Println("No issues to export.")
		return nil
	}

	now := time.Now().UTC()
	rows := make([]LinearIssue, 0, len(issues))
	for _, issue := range issues {
		row, err := issueToRow(issue, now)
		if err != nil {
			return fmt.Errorf("failed to encode issue %s: %w", issue.ID, err)
		}
		rows = append(rows, row)
	}

	result := db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"title", "status", "project", "cycle", "description",
			"labels", "comments", "history", "created_at", "updated_at",
		}),
	}).Create(&rows)

	if result.Error != nil {
		return fmt.Errorf("writing to database: %w", result.Error)
	}

	fmt.Printf("Successfully exported %d issues to the database.\n", result.RowsAffected)
	return nil
}

func issueToRow(issue Issue, syncedAt time.Time) (LinearIssue, error) {
	labels, err := json.Marshal(issue.Labels)
	if err != nil {
		return LinearIssue{}, fmt.Errorf("labels: %w", err)
	}
	comments, err := json.Marshal(issue.Comments)
	if err != nil {
		return LinearIssue{}, fmt.Errorf("comments: %w", err)
	}
	history, err := json.Marshal(issue.History)
	if err != nil {
		return LinearIssue{}, fmt.Errorf("history: %w", err)
	}

	return LinearIssue{
		ID:             issue.ID,
		Title:          issue.Title,
		Status:         issue.Status,
		Project:        issue.Project,
		Cycle:          issue.Cycle,
		Description:    issue.Description,
		Labels:         datatypes.JSON(labels),
		Comments:       datatypes.JSON(comments),
		History:        datatypes.JSON(history),
		IssueCreatedAt: issue.CreatedAt,
		SyncedAt:       syncedAt,
	}, nil
}
