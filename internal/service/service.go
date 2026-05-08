package service

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"project-management-platform/internal/domain/entity"
	domainrepo "project-management-platform/internal/domain/repository"
)

var mentionRe = regexp.MustCompile(`@([a-zA-Z0-9._\-]+)`)

var workflow = map[string][]string{
	"todo":        {"in_progress"},
	"in_progress": {"in_review"},
	"in_review":   {"done"},
	"done":        {},
}

var allowedIssueTypes = map[string]struct{}{
	"epic":    {},
	"story":   {},
	"task":    {},
	"bug":     {},
	"subtask": {},
}

type Broadcaster interface {
	Broadcast(projectID string, eventType string, payload any)
}

type Service struct {
	repo        domainrepo.Repository
	broadcaster Broadcaster
}

func New(repo domainrepo.Repository, broadcaster Broadcaster) *Service {
	return &Service{repo: repo, broadcaster: broadcaster}
}

func (s *Service) CreateProject(ctx context.Context, userID, name, key string) (*entity.Project, error) {
	p, err := s.repo.CreateProject(ctx, name, key)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{
		ProjectID: p.ID, ActorID: userID, EventType: "project_created", Metadata: "{}",
	})
	return p, nil
}

func (s *Service) CreateIssue(ctx context.Context, in domainrepo.CreateIssueInput) (*entity.Issue, error) {
	if in.Type == "" {
		in.Type = "task"
	}
	if _, ok := allowedIssueTypes[in.Type]; !ok {
		return nil, &ValidationError{
			Message: "invalid issue type",
			Details: map[string]any{"allowed": []string{"epic", "story", "task", "bug", "subtask"}},
		}
	}
	if in.Type == "epic" && in.ParentID != nil {
		return nil, &ValidationError{
			Message: "epic cannot have parent",
			Details: map[string]any{"type": in.Type},
		}
	}
	if in.Type == "subtask" && in.ParentID == nil {
		return nil, &ValidationError{
			Message: "subtask requires parent_id",
			Details: map[string]any{"type": in.Type},
		}
	}
	it, err := s.repo.CreateIssue(ctx, in)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{
		ProjectID: it.ProjectID, IssueID: &it.ID, ActorID: in.ReporterID, EventType: "issue_created", Metadata: mustJSON(map[string]any{"status": it.Status}),
	})
	if in.AssigneeID != nil && *in.AssigneeID != "" && *in.AssigneeID != in.ReporterID {
		_ = s.repo.CreateNotification(ctx, domainrepo.NotificationInput{
			UserID: *in.AssigneeID, ProjectID: it.ProjectID, IssueID: &it.ID, Type: "assignment",
			Message: "You were assigned to issue " + it.IssueKey,
			Metadata: mustJSON(map[string]any{"issue_id": it.ID, "issue_key": it.IssueKey, "actor_id": in.ReporterID}),
		})
	}
	s.broadcaster.Broadcast(it.ProjectID, "issue_created", it)
	return it, nil
}

func (s *Service) UpdateIssue(ctx context.Context, issueID, actorID string, in domainrepo.UpdateIssueInput) (*entity.Issue, error) {
	before, berr := s.repo.GetIssueByID(ctx, issueID)
	if berr != nil {
		return nil, berr
	}
	it, err := s.repo.UpdateIssue(ctx, issueID, in)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{
		ProjectID: it.ProjectID, IssueID: &it.ID, ActorID: actorID, EventType: "issue_updated", Metadata: "{}",
	})
	if in.AssigneeID != nil && *in.AssigneeID != "" && (before.AssigneeID == nil || *before.AssigneeID != *in.AssigneeID) && *in.AssigneeID != actorID {
		_ = s.repo.CreateNotification(ctx, domainrepo.NotificationInput{
			UserID: *in.AssigneeID, ProjectID: it.ProjectID, IssueID: &it.ID, Type: "assignment",
			Message: "You were assigned to issue " + it.IssueKey,
			Metadata: mustJSON(map[string]any{"issue_id": it.ID, "issue_key": it.IssueKey, "actor_id": actorID}),
		})
	}
	_ = s.notifyWatchers(ctx, it, actorID, "issue_updated", "Issue "+it.IssueKey+" was updated")
	s.broadcaster.Broadcast(it.ProjectID, "issue_updated", it)
	return it, nil
}

func (s *Service) TransitionIssue(ctx context.Context, issueID, nextStatus, actorID string) (*entity.Issue, error) {
	current, err := s.repo.GetIssueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	allowed := workflow[current.Status]
	ok := false
	for _, nxt := range allowed {
		if nxt == nextStatus {
			ok = true
			break
		}
	}
	if !ok {
		return nil, &ValidationError{Message: "invalid status transition", Details: map[string]any{"from": current.Status, "allowed": allowed}}
	}
	it, err := s.repo.TransitionIssue(ctx, issueID, nextStatus)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{
		ProjectID: it.ProjectID, IssueID: &it.ID, ActorID: actorID, EventType: "issue_transitioned", Metadata: mustJSON(map[string]any{"from": current.Status, "to": nextStatus}),
	})
	if it.AssigneeID != nil && *it.AssigneeID != "" && *it.AssigneeID != actorID {
		_ = s.repo.CreateNotification(ctx, domainrepo.NotificationInput{
			UserID: *it.AssigneeID, ProjectID: it.ProjectID, IssueID: &it.ID, Type: "status_changed",
			Message: "Issue " + it.IssueKey + " moved to " + nextStatus,
			Metadata: mustJSON(map[string]any{"issue_id": it.ID, "issue_key": it.IssueKey, "actor_id": actorID, "from_status": current.Status, "to_status": nextStatus}),
		})
	}
	_ = s.notifyWatchers(ctx, it, actorID, "status_changed", "Issue "+it.IssueKey+" moved to "+nextStatus)
	s.broadcaster.Broadcast(it.ProjectID, "issue_moved", it)
	return it, nil
}

func (s *Service) CreateSprint(ctx context.Context, projectID, name, actorID string) (*entity.Sprint, error) {
	sp, err := s.repo.CreateSprint(ctx, projectID, name)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{ProjectID: projectID, ActorID: actorID, EventType: "sprint_created", Metadata: "{}"})
	s.broadcaster.Broadcast(projectID, "sprint_updated", sp)
	return sp, nil
}

func (s *Service) ListSprints(ctx context.Context, projectID string, limit, offset int) ([]entity.Sprint, error) {
	return s.repo.ListSprints(ctx, projectID, limit, offset)
}

func (s *Service) UpdateSprint(ctx context.Context, sprintID, name, actorID string) (*entity.Sprint, error) {
	sp, err := s.repo.UpdateSprint(ctx, sprintID, name)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{ProjectID: sp.ProjectID, ActorID: actorID, EventType: "sprint_updated", Metadata: mustJSON(map[string]any{"sprint_id": sp.ID})})
	s.broadcaster.Broadcast(sp.ProjectID, "sprint_updated", sp)
	return sp, nil
}

func (s *Service) DeleteSprint(ctx context.Context, sprintID, actorID string) error {
	sp, err := s.repo.GetSprintByID(ctx, sprintID)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteSprint(ctx, sprintID); err != nil {
		return err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{ProjectID: sp.ProjectID, ActorID: actorID, EventType: "sprint_deleted", Metadata: mustJSON(map[string]any{"sprint_id": sprintID})})
	s.broadcaster.Broadcast(sp.ProjectID, "sprint_updated", map[string]any{"id": sprintID, "deleted": true})
	return nil
}

func (s *Service) StartSprint(ctx context.Context, sprintID, actorID string) (*entity.Sprint, error) {
	sp, err := s.repo.StartSprint(ctx, sprintID)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{ProjectID: sp.ProjectID, ActorID: actorID, EventType: "sprint_started", Metadata: "{}"})
	s.broadcaster.Broadcast(sp.ProjectID, "sprint_updated", sp)
	return sp, nil
}

func (s *Service) CompleteSprint(ctx context.Context, sprintID, nextSprintID, actorID string) (*entity.Sprint, error) {
	sp, err := s.repo.CompleteSprint(ctx, sprintID, nextSprintID)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{ProjectID: sp.ProjectID, ActorID: actorID, EventType: "sprint_completed", Metadata: "{}"})
	s.broadcaster.Broadcast(sp.ProjectID, "sprint_updated", sp)
	return sp, nil
}

func (s *Service) AddComment(ctx context.Context, issueID string, parentID *string, actorID, body string) (*entity.Comment, error) {
	it, err := s.repo.GetIssueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	c, err := s.repo.CreateComment(ctx, issueID, parentID, actorID, body)
	if err != nil {
		return nil, err
	}
	_ = s.repo.InsertActivity(ctx, domainrepo.ActivityInput{ProjectID: it.ProjectID, IssueID: &it.ID, ActorID: actorID, EventType: "comment_added", Metadata: "{}"})
	_ = s.notifyWatchers(ctx, it, actorID, "comment_added", "New comment on issue "+it.IssueKey)
	mentioned := extractMentionTokens(body)
	for _, token := range mentioned {
		uid := s.resolveMentionedUserID(ctx, token)
		if uid == "" || uid == actorID {
			continue
		}
		_ = s.repo.CreateNotification(ctx, domainrepo.NotificationInput{
			UserID: uid, ProjectID: it.ProjectID, IssueID: &it.ID, Type: "mention",
			Message: "You were mentioned on issue " + it.IssueKey,
			Metadata: mustJSON(map[string]any{"issue_id": it.ID, "issue_key": it.IssueKey, "actor_id": actorID, "mention": token}),
		})
	}
	s.broadcaster.Broadcast(it.ProjectID, "comment_added", c)
	return c, nil
}

func (s *Service) WatchIssue(ctx context.Context, issueID, userID string) error {
	return s.repo.AddIssueWatcher(ctx, issueID, userID)
}

func (s *Service) UnwatchIssue(ctx context.Context, issueID, userID string) error {
	return s.repo.RemoveIssueWatcher(ctx, issueID, userID)
}

func (s *Service) ListNotifications(ctx context.Context, userID string, limit, offset int) ([]entity.Notification, error) {
	return s.repo.ListNotifications(ctx, userID, limit, offset)
}

func (s *Service) ListNotificationsCursor(ctx context.Context, userID string, limit int, cursor string) ([]entity.Notification, string, error) {
	return s.repo.ListNotificationsCursor(ctx, userID, limit, cursor)
}

func (s *Service) MarkNotificationRead(ctx context.Context, notificationID, userID string) error {
	return s.repo.MarkNotificationRead(ctx, notificationID, userID)
}

func (s *Service) GetBoard(ctx context.Context, projectID string) (map[string][]entity.Issue, error) {
	return s.repo.GetBoard(ctx, projectID)
}
func (s *Service) ListIssues(ctx context.Context, projectID string, filter domainrepo.IssueFilter) ([]entity.Issue, error) {
	return s.repo.ListIssues(ctx, projectID, filter)
}
func (s *Service) ListComments(ctx context.Context, issueID string) ([]entity.Comment, error) {
	return s.repo.ListComments(ctx, issueID)
}
func (s *Service) ListActivity(ctx context.Context, projectID string, limit, offset int) ([]entity.ActivityLog, error) {
	return s.repo.ListActivity(ctx, projectID, limit, offset)
}
func (s *Service) ListActivityCursor(ctx context.Context, projectID string, limit int, cursor string) ([]entity.ActivityLog, string, error) {
	return s.repo.ListActivityCursor(ctx, projectID, limit, cursor)
}
func (s *Service) SearchIssues(ctx context.Context, filter domainrepo.IssueFilter) ([]entity.Issue, error) {
	return s.repo.SearchIssues(ctx, filter)
}
func (s *Service) SearchIssuesCursor(ctx context.Context, filter domainrepo.IssueFilter, cursor string) ([]entity.Issue, string, error) {
	return s.repo.SearchIssuesCursor(ctx, filter, cursor)
}

type ValidationError struct {
	Message string
	Details map[string]any
}

func (e *ValidationError) Error() string { return e.Message }

func IsValidationError(err error) (*ValidationError, bool) {
	var v *ValidationError
	ok := errors.As(err, &v)
	return v, ok
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func extractMentionTokens(body string) []string {
	matches := mentionRe.FindAllStringSubmatch(body, -1)
	seen := map[string]struct{}{}
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		token := m[1]
		if _, ok := seen[token]; ok {
			continue
		}
		seen[token] = struct{}{}
		out = append(out, token)
	}
	return out
}

func (s *Service) notifyWatchers(ctx context.Context, issue *entity.Issue, actorID, typ, message string) error {
	ids, err := s.repo.ListIssueWatcherIDs(ctx, issue.ID)
	if err != nil {
		return err
	}
	for _, uid := range ids {
		if uid == actorID {
			continue
		}
		_ = s.repo.CreateNotification(ctx, domainrepo.NotificationInput{
			UserID: uid, ProjectID: issue.ProjectID, IssueID: &issue.ID, Type: typ, Message: message,
			Metadata: mustJSON(map[string]any{"issue_id": issue.ID, "issue_key": issue.IssueKey, "actor_id": actorID, "event_type": typ}),
		})
	}
	return nil
}

func (s *Service) resolveMentionedUserID(ctx context.Context, token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if u, err := s.repo.GetUserByID(ctx, token); err == nil {
		return u.ID
	}
	if strings.Contains(token, "@") {
		if u, err := s.repo.GetUserByEmail(ctx, token); err == nil {
			return u.ID
		}
	}
	normalized := strings.ReplaceAll(token, "_", " ")
	if u, err := s.repo.GetUserByDisplayName(ctx, normalized); err == nil {
		return u.ID
	}
	return ""
}
