package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"git.sr.ht/~emersion/gqlclient"
)

// Issue represents a simplified Linear issue.
type Issue struct {
	ID          string
	Title       string
	CreatedAt   time.Time
	Status      string
	Project     string
	Labels      []string
	Description string
	Comments    []Comment
	Cycle       string
	History     []HistoryEntry
}

// Comment represents a simplified Linear comment.
type Comment struct {
	Body      string
	User      string
	CreatedAt time.Time
}

// HistoryEntry represents a single entry in an issue's history.
type HistoryEntry struct {
	Actor string
	Date  time.Time
	From  string
	To    string
}

// NewClient creates a new Linear API client.
func NewClient(apiKey string) *gqlclient.Client {
	return NewClientWithURL(apiKey, "https://api.linear.app/graphql")
}

// NewClientWithURL creates a new Linear API client with a custom URL.
func NewClientWithURL(apiKey, url string) *gqlclient.Client {
	httpClient := &http.Client{
		Transport: &authTransport{
			apiKey: apiKey,
			base:   http.DefaultTransport,
		},
	}
	return gqlclient.New(url, httpClient)
}

// authTransport is an http.RoundTripper that adds an Authorization header to requests.
type authTransport struct {
	apiKey string
	base   http.RoundTripper
}

// RoundTrip implements the http.RoundTripper interface.
func (t *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("Authorization", t.apiKey)
	return t.base.RoundTrip(req)
}

// GetIssues fetches issues older than the specified duration.
func GetIssues(ctx context.Context, client *gqlclient.Client, olderThan time.Duration) ([]Issue, error) {
	var allIssues []Issue
	var after *string
	first := 50
	doneStatus := "Done"

	for {
		cutoff := time.Now().Add(-olderThan)
		dateTime := cutoff.Format(time.RFC3339)

		query := `
			query Issues($first: Int!, $after: String, $filter: IssueFilter) {
				issues(first: $first, after: $after, filter: $filter) {
					nodes {
						id
						identifier
						title
						createdAt
						description
						state {
							name
						}
						project {
							name
						}
						labels {
							nodes {
								name
							}
						}
						cycle {
							name
							number
						}
						comments {
							nodes {
								body
								user {
									name
								}
								createdAt
							}
						}
						history {
							nodes {
								actor {
									name
								}
								createdAt
								fromState {
									name
								}
								toState {
									name
								}
							}
						}
					}
					pageInfo {
						hasNextPage
						endCursor
					}
				}
			}
		`

		op := gqlclient.NewOperation(query)
		op.Var("first", first)
		op.Var("after", after)
		op.Var("filter", map[string]interface{}{
			"createdAt": map[string]interface{}{
				"lt": dateTime,
			},
			"state": map[string]interface{}{
				"name": map[string]interface{}{
					"eq": doneStatus,
				},
			},
		})

		var resp struct {
			Issues struct {
				Nodes []struct {
					ID          string
					Identifier  string
					Title       string
					CreatedAt   string
					Description *string
					State       *struct {
						Name string
					}
					Project *struct {
						Name string
					}
					Labels struct {
						Nodes []struct {
							Name string
						}
					}
					Cycle *struct {
						Name   *string
						Number float64
					}
					Comments struct {
						Nodes []struct {
							Body string
							User struct {
								Name string
							}
							CreatedAt string
						}
					}
					History struct {
						Nodes []struct {
							Actor struct {
								Name string
							}
							CreatedAt string
							FromState *struct {
								Name string
							}
							ToState *struct {
								Name string
							}
						}
					}
				}
				PageInfo struct {
					HasNextPage bool
					EndCursor   *string
				}
			}
		}

		if err := client.Execute(ctx, op, &resp); err != nil {
			return nil, fmt.Errorf("failed to execute query: %w", err)
		}

		for _, node := range resp.Issues.Nodes {
			var createdAt time.Time
			if node.CreatedAt != "" {
				var err error
				createdAt, err = time.Parse(time.RFC3339, node.CreatedAt)
				if err != nil {
					return nil, fmt.Errorf("failed to parse CreatedAt: %w", err)
				}
			}

			var labels []string
			for _, label := range node.Labels.Nodes {
				labels = append(labels, label.Name)
			}

			var project string
			if node.Project != nil {
				project = node.Project.Name
			}

			var description string
			if node.Description != nil {
				description = *node.Description
			}

			var comments []Comment
			for _, commentNode := range node.Comments.Nodes {
				userName := strings.Split(commentNode.User.Name, "@")[0]
				var commentCreatedAt time.Time
				if commentNode.CreatedAt != "" {
					var err error
					commentCreatedAt, err = time.Parse(time.RFC3339, commentNode.CreatedAt)
					if err != nil {
						return nil, fmt.Errorf("failed to parse comment CreatedAt: %w", err)
					}
				}
				comments = append(comments, Comment{
					Body:      commentNode.Body,
					User:      userName,
					CreatedAt: commentCreatedAt,
				})
			}

			var cycle string
			if node.Cycle != nil {
				if node.Cycle.Name != nil {
					cycle = *node.Cycle.Name
				} else {
					cycle = fmt.Sprintf("Cycle %d", int(node.Cycle.Number))
				}
			}

			var history []HistoryEntry
			for _, historyNode := range node.History.Nodes {
				var from, to string
				if historyNode.FromState == nil {
					from = "Created"
				} else {
					from = historyNode.FromState.Name
				}
				if historyNode.ToState == nil {
					continue
				}
				to = historyNode.ToState.Name

				var actor string
				if historyNode.Actor.Name != "" {
					actor = strings.Split(historyNode.Actor.Name, "@")[0]
				}

				var historyCreatedAt time.Time
				if historyNode.CreatedAt != "" {
					var err error
					historyCreatedAt, err = time.Parse(time.RFC3339, historyNode.CreatedAt)
					if err != nil {
						return nil, fmt.Errorf("failed to parse history CreatedAt: %w", err)
					}
				}

				history = append(history, HistoryEntry{
					Actor: actor,
					Date:  historyCreatedAt,
					From:  from,
					To:    to,
				})
			}

			var status string
			if node.State != nil {
				status = node.State.Name
			}

			allIssues = append(allIssues, Issue{
				ID:          node.Identifier,
				Title:       node.Title,
				CreatedAt:   createdAt,
				Status:      status,
				Project:     project,
				Labels:      labels,
				Description: description,
				Comments:    comments,
				Cycle:       cycle,
				History:     history,
			})
		}

		if !resp.Issues.PageInfo.HasNextPage {
			break
		}
		after = resp.Issues.PageInfo.EndCursor
	}

	return allIssues, nil
}

// GetIssue fetches a single issue by its identifier.
func GetIssue(ctx context.Context, client *gqlclient.Client, issueID string) (Issue, error) {
	query := `
		query Issue($id: String!) {
			issue(id: $id) {
				id
				identifier
				title
				createdAt
				description
				state {
					name
				}
				project {
					name
				}
				labels {
					nodes {
						name
					}
				}
				cycle {
					name
					number
				}
				comments {
					nodes {
						body
						user {
							name
						}
						createdAt
					}
				}
				history {
					nodes {
						actor {
							name
						}
						createdAt
						fromState {
							name
						}
						toState {
							name
						}
					}
				}
			}
		}
	`

	op := gqlclient.NewOperation(query)
	op.Var("id", issueID)

	var resp struct {
		Issue struct {
			ID          string
			Identifier  string
			Title       string
			CreatedAt   string
			Description *string
			State       *struct {
				Name string
			}
			Project *struct {
				Name string
			}
			Labels struct {
				Nodes []struct {
					Name string
				}
			}
			Cycle *struct {
				Name   *string
				Number float64
			}
			Comments struct {
				Nodes []struct {
					Body string
					User struct {
						Name string
					}
					CreatedAt string
				}
			}
			History struct {
				Nodes []struct {
					Actor struct {
						Name string
					}
					CreatedAt string
					FromState *struct {
						Name string
					}
					ToState *struct {
						Name string
					}
				}
			}
		}
	}

	if err := client.Execute(ctx, op, &resp); err != nil {
		return Issue{}, fmt.Errorf("failed to execute query: %w", err)
	}

	var createdAt time.Time
	if resp.Issue.CreatedAt != "" {
		var err error
		createdAt, err = time.Parse(time.RFC3339, resp.Issue.CreatedAt)
		if err != nil {
			return Issue{}, fmt.Errorf("failed to parse CreatedAt: %w", err)
		}
	}

	var labels []string
	for _, label := range resp.Issue.Labels.Nodes {
		labels = append(labels, label.Name)
	}

	var project string
	if resp.Issue.Project != nil {
		project = resp.Issue.Project.Name
	}

	var description string
	if resp.Issue.Description != nil {
		description = *resp.Issue.Description
	}

	var comments []Comment
	for _, commentNode := range resp.Issue.Comments.Nodes {
		userName := strings.Split(commentNode.User.Name, "@")[0]
		var commentCreatedAt time.Time
		if commentNode.CreatedAt != "" {
			var err error
			commentCreatedAt, err = time.Parse(time.RFC3339, commentNode.CreatedAt)
			if err != nil {
				return Issue{}, fmt.Errorf("failed to parse comment CreatedAt: %w", err)
			}
		}
		comments = append(comments, Comment{
			Body:      commentNode.Body,
			User:      userName,
			CreatedAt: commentCreatedAt,
		})
	}

	var cycle string
	if resp.Issue.Cycle != nil {
		if resp.Issue.Cycle.Name != nil {
			cycle = *resp.Issue.Cycle.Name
		} else {
			cycle = fmt.Sprintf("Cycle %d", int(resp.Issue.Cycle.Number))
		}
	}

	var history []HistoryEntry
	for _, historyNode := range resp.Issue.History.Nodes {
		var from, to string
		if historyNode.FromState == nil {
			from = "Created"
		} else {
			from = historyNode.FromState.Name
		}
		if historyNode.ToState == nil {
			continue
		}
		to = historyNode.ToState.Name

		var actor string
		if historyNode.Actor.Name != "" {
			actor = strings.Split(historyNode.Actor.Name, "@")[0]
		}

		var historyCreatedAt time.Time
		if historyNode.CreatedAt != "" {
			var err error
			historyCreatedAt, err = time.Parse(time.RFC3339, historyNode.CreatedAt)
			if err != nil {
				return Issue{}, fmt.Errorf("failed to parse history CreatedAt: %w", err)
			}
		}

		history = append(history, HistoryEntry{
			Actor: actor,
			Date:  historyCreatedAt,
			From:  from,
			To:    to,
		})
	}

	var status string
	if resp.Issue.State != nil {
		status = resp.Issue.State.Name
	}

	return Issue{
		ID:          resp.Issue.Identifier,
		Title:       resp.Issue.Title,
		CreatedAt:   createdAt,
		Status:      status,
		Project:     project,
		Labels:      labels,
		Description: description,
		Comments:    comments,
		Cycle:       cycle,
		History:     history,
	}, nil
}
