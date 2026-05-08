package repository

import (
	"context"

	"project-management-platform/internal/domain/entity"
)

type IssueFilter struct {
	Status     string
	AssigneeID string
	SprintID   string
	Type       string
	Limit      int
	Offset     int
	Query      string
	ProjectID  string
}

type Repository interface {
	CreateProject(ctx context.Context, name, key string) (*entity.Project, error)
	CreateUser(ctx context.Context, email, displayName, passwordHash string) (*entity.User, error)
	GetUserByEmail(ctx context.Context, email string) (*entity.User, error)
	CreateIssue(ctx context.Context, input CreateIssueInput) (*entity.Issue, error)
	UpdateIssue(ctx context.Context, issueID string, input UpdateIssueInput) (*entity.Issue, error)
	GetIssueByID(ctx context.Context, issueID string) (*entity.Issue, error)
	ListIssues(ctx context.Context, projectID string, filter IssueFilter) ([]entity.Issue, error)
	GetBoard(ctx context.Context, projectID string) (map[string][]entity.Issue, error)
	TransitionIssue(ctx context.Context, issueID, nextStatus string) (*entity.Issue, error)
	CreateSprint(ctx context.Context, projectID, name string) (*entity.Sprint, error)
	ListSprints(ctx context.Context, projectID string, limit, offset int) ([]entity.Sprint, error)
	GetSprintByID(ctx context.Context, sprintID string) (*entity.Sprint, error)
	UpdateSprint(ctx context.Context, sprintID, name string) (*entity.Sprint, error)
	DeleteSprint(ctx context.Context, sprintID string) error
	StartSprint(ctx context.Context, sprintID string) (*entity.Sprint, error)
	CompleteSprint(ctx context.Context, sprintID, nextSprintID string) (*entity.Sprint, error)
	CreateComment(ctx context.Context, issueID string, parentID *string, authorID, body string) (*entity.Comment, error)
	ListComments(ctx context.Context, issueID string) ([]entity.Comment, error)
	AddIssueWatcher(ctx context.Context, issueID, userID string) error
	RemoveIssueWatcher(ctx context.Context, issueID, userID string) error
	ListIssueWatcherIDs(ctx context.Context, issueID string) ([]string, error)
	GetUserByID(ctx context.Context, userID string) (*entity.User, error)
	GetUserByDisplayName(ctx context.Context, displayName string) (*entity.User, error)
	CreateNotification(ctx context.Context, input NotificationInput) error
	ListNotifications(ctx context.Context, userID string, limit, offset int) ([]entity.Notification, error)
	ListNotificationsCursor(ctx context.Context, userID string, limit int, cursor string) ([]entity.Notification, string, error)
	MarkNotificationRead(ctx context.Context, notificationID, userID string) error
	ListActivity(ctx context.Context, projectID string, limit, offset int) ([]entity.ActivityLog, error)
	ListActivityCursor(ctx context.Context, projectID string, limit int, cursor string) ([]entity.ActivityLog, string, error)
	SearchIssues(ctx context.Context, filter IssueFilter) ([]entity.Issue, error)
	SearchIssuesCursor(ctx context.Context, filter IssueFilter, cursor string) ([]entity.Issue, string, error)
	InsertActivity(ctx context.Context, input ActivityInput) error
}

type CreateIssueInput struct {
	ProjectID   string
	Type        string
	ParentID    *string
	Title       string
	Description string
	Priority    string
	AssigneeID  *string
	ReporterID  string
	SprintID    *string
}

type UpdateIssueInput struct {
	Title           *string `json:"title,omitempty"`
	Description     *string `json:"description,omitempty"`
	Priority        *string `json:"priority,omitempty"`
	AssigneeID      *string `json:"assignee_id,omitempty"`
	SprintID        *string `json:"sprint_id,omitempty"`
	ExpectedVersion *int64  `json:"version,omitempty"`
}

type ActivityInput struct {
	ProjectID string
	IssueID   *string
	ActorID   string
	EventType string
	Metadata  string
}

type NotificationInput struct {
	UserID    string
	ProjectID string
	IssueID   *string
	Type      string
	Message   string
	Metadata  string
}
