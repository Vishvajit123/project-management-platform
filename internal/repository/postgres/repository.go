package postgres

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"project-management-platform/internal/domain/entity"
	domainrepo "project-management-platform/internal/domain/repository"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) CreateProject(ctx context.Context, name, key string) (*entity.Project, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO projects (id,name,key) VALUES ($1,$2,$3) RETURNING id,name,key,created_at,updated_at`, uuid.NewString(), name, strings.ToUpper(key))
	var p entity.Project
	if err := row.Scan(&p.ID, &p.Name, &p.Key, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repository) CreateUser(ctx context.Context, email, displayName, passwordHash string) (*entity.User, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO users (id,email,display_name,password_hash) VALUES ($1,$2,$3,$4) RETURNING id,email,display_name,password_hash,created_at`,
		uuid.NewString(), strings.ToLower(email), displayName, passwordHash)
	var u entity.User
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) GetUserByEmail(ctx context.Context, email string) (*entity.User, error) {
	row := r.db.QueryRow(ctx, `SELECT id,email,display_name,password_hash,created_at FROM users WHERE email=$1`, strings.ToLower(email))
	var u entity.User
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) GetUserByID(ctx context.Context, userID string) (*entity.User, error) {
	row := r.db.QueryRow(ctx, `SELECT id,email,display_name,password_hash,created_at FROM users WHERE id=$1`, userID)
	var u entity.User
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) GetUserByDisplayName(ctx context.Context, displayName string) (*entity.User, error) {
	row := r.db.QueryRow(ctx, `SELECT id,email,display_name,password_hash,created_at FROM users WHERE LOWER(display_name)=LOWER($1)`, displayName)
	var u entity.User
	if err := row.Scan(&u.ID, &u.Email, &u.DisplayName, &u.PasswordHash, &u.CreatedAt); err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *Repository) CreateIssue(ctx context.Context, in domainrepo.CreateIssueInput) (*entity.Issue, error) {
	var key string
	if err := r.db.QueryRow(ctx, `SELECT key FROM projects WHERE id=$1`, in.ProjectID).Scan(&key); err != nil {
		return nil, err
	}
	var num int
	if err := r.db.QueryRow(ctx, `SELECT COALESCE(MAX(issue_number),0)+1 FROM issues WHERE project_id=$1`, in.ProjectID).Scan(&num); err != nil {
		return nil, err
	}
	issueKey := fmt.Sprintf("%s-%d", key, num)
	row := r.db.QueryRow(ctx, `INSERT INTO issues (id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'todo',$9,$10,$11,$12)
	RETURNING id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id,version,created_at,updated_at`,
		uuid.NewString(), in.ProjectID, num, issueKey, in.Type, in.ParentID, in.Title, in.Description, in.Priority, in.AssigneeID, in.ReporterID, in.SprintID)
	return scanIssue(row)
}

func (r *Repository) UpdateIssue(ctx context.Context, issueID string, in domainrepo.UpdateIssueInput) (*entity.Issue, error) {
	var sets []string
	var args []any
	pos := 1

	if in.Title != nil {
		sets = append(sets, fmt.Sprintf("title=$%d", pos))
		args = append(args, *in.Title)
		pos++
	}
	if in.Description != nil {
		sets = append(sets, fmt.Sprintf("description=$%d", pos))
		args = append(args, *in.Description)
		pos++
	}
	if in.Priority != nil {
		sets = append(sets, fmt.Sprintf("priority=$%d", pos))
		args = append(args, *in.Priority)
		pos++
	}
	if in.AssigneeID != nil {
		sets = append(sets, fmt.Sprintf("assignee_id=$%d", pos))
		args = append(args, *in.AssigneeID)
		pos++
	}
	if in.SprintID != nil {
		sets = append(sets, fmt.Sprintf("sprint_id=$%d", pos))
		args = append(args, *in.SprintID)
		pos++
	}

	if len(sets) == 0 {
		return r.GetIssueByID(ctx, issueID)
	}

	sets = append(sets, "version=version+1", "updated_at=NOW()")
	q := fmt.Sprintf(
		"UPDATE issues SET %s WHERE id=$%d",
		strings.Join(sets, ", "),
		pos,
	)
	args = append(args, issueID)
	pos++

	if in.ExpectedVersion != nil {
		q += fmt.Sprintf(" AND version=$%d", pos)
		args = append(args, *in.ExpectedVersion)
	}

	q += ` RETURNING id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id,version,created_at,updated_at`

	row := r.db.QueryRow(ctx, q, args...)
	it, err := scanIssue(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			current, gerr := r.GetIssueByID(ctx, issueID)
			if gerr != nil {
				return nil, gerr
			}
			return nil, &domainrepo.VersionConflictError{Current: current}
		}
		return nil, err
	}
	return it, nil
}

func (r *Repository) GetIssueByID(ctx context.Context, issueID string) (*entity.Issue, error) {
	row := r.db.QueryRow(ctx, `SELECT id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id,version,created_at,updated_at FROM issues WHERE id=$1`, issueID)
	return scanIssue(row)
}

func (r *Repository) ListIssues(ctx context.Context, projectID string, f domainrepo.IssueFilter) ([]entity.Issue, error) {
	base := `SELECT id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id,version,created_at,updated_at FROM issues WHERE project_id=$1`
	args := []any{projectID}
	i := 2
	if f.Status != "" {
		base += fmt.Sprintf(" AND status=$%d", i)
		args = append(args, f.Status)
		i++
	}
	if f.AssigneeID != "" {
		base += fmt.Sprintf(" AND assignee_id=$%d", i)
		args = append(args, f.AssigneeID)
		i++
	}
	if f.SprintID != "" {
		base += fmt.Sprintf(" AND sprint_id=$%d", i)
		args = append(args, f.SprintID)
		i++
	}
	if f.Type != "" {
		base += fmt.Sprintf(" AND type=$%d", i)
		args = append(args, f.Type)
		i++
	}
	base += " ORDER BY updated_at DESC"
	if f.Limit == 0 {
		f.Limit = 20
	}
	base += fmt.Sprintf(" LIMIT $%d OFFSET $%d", i, i+1)
	args = append(args, f.Limit, f.Offset)
	return r.queryIssues(ctx, base, args...)
}

func (r *Repository) GetBoard(ctx context.Context, projectID string) (map[string][]entity.Issue, error) {
	issues, err := r.queryIssues(ctx, `SELECT id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id,version,created_at,updated_at FROM issues WHERE project_id=$1 ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	out := map[string][]entity.Issue{"todo": {}, "in_progress": {}, "in_review": {}, "done": {}}
	for _, it := range issues {
		out[it.Status] = append(out[it.Status], it)
	}
	return out, nil
}

func (r *Repository) TransitionIssue(ctx context.Context, issueID, nextStatus string) (*entity.Issue, error) {
	row := r.db.QueryRow(ctx, `UPDATE issues SET status=$2,version=version+1,updated_at=NOW() WHERE id=$1 RETURNING id,project_id,issue_number,issue_key,type,parent_id,title,description,status,priority,assignee_id,reporter_id,sprint_id,version,created_at,updated_at`, issueID, nextStatus)
	return scanIssue(row)
}

func (r *Repository) CreateSprint(ctx context.Context, projectID, name string) (*entity.Sprint, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO sprints (id,project_id,name,state) VALUES ($1,$2,$3,'planned') RETURNING id,project_id,name,start_date,end_date,state,created_at,updated_at`, uuid.NewString(), projectID, name)
	return scanSprint(row)
}

func (r *Repository) StartSprint(ctx context.Context, sprintID string) (*entity.Sprint, error) {
	row := r.db.QueryRow(ctx, `UPDATE sprints SET state='active',start_date=COALESCE(start_date,NOW()),updated_at=NOW() WHERE id=$1 RETURNING id,project_id,name,start_date,end_date,state,created_at,updated_at`, sprintID)
	return scanSprint(row)
}

func (r *Repository) ListSprints(ctx context.Context, projectID string, limit, offset int) ([]entity.Sprint, error) {
	if limit == 0 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `SELECT id,project_id,name,start_date,end_date,state,created_at,updated_at FROM sprints WHERE project_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.Sprint
	for rows.Next() {
		var s entity.Sprint
		if err := rows.Scan(&s.ID, &s.ProjectID, &s.Name, &s.StartDate, &s.EndDate, &s.State, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) GetSprintByID(ctx context.Context, sprintID string) (*entity.Sprint, error) {
	row := r.db.QueryRow(ctx, `SELECT id,project_id,name,start_date,end_date,state,created_at,updated_at FROM sprints WHERE id=$1`, sprintID)
	return scanSprint(row)
}

func (r *Repository) UpdateSprint(ctx context.Context, sprintID, name string) (*entity.Sprint, error) {
	row := r.db.QueryRow(ctx, `UPDATE sprints SET name=$2,updated_at=NOW() WHERE id=$1 RETURNING id,project_id,name,start_date,end_date,state,created_at,updated_at`, sprintID, name)
	return scanSprint(row)
}

func (r *Repository) DeleteSprint(ctx context.Context, sprintID string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM sprints WHERE id=$1`, sprintID)
	return err
}

func (r *Repository) CompleteSprint(ctx context.Context, sprintID, nextSprintID string) (*entity.Sprint, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if nextSprintID == "" {
		_, err = tx.Exec(ctx, `UPDATE issues SET sprint_id=NULL,version=version+1,updated_at=NOW() WHERE sprint_id=$1 AND status <> 'done'`, sprintID)
	} else {
		_, err = tx.Exec(ctx, `UPDATE issues SET sprint_id=$2,version=version+1,updated_at=NOW() WHERE sprint_id=$1 AND status <> 'done'`, sprintID, nextSprintID)
	}
	if err != nil {
		return nil, err
	}
	row := tx.QueryRow(ctx, `UPDATE sprints SET state='completed',end_date=COALESCE(end_date,NOW()),updated_at=NOW() WHERE id=$1 RETURNING id,project_id,name,start_date,end_date,state,created_at,updated_at`, sprintID)
	s, err := scanSprint(row)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (r *Repository) CreateComment(ctx context.Context, issueID string, parentID *string, authorID, body string) (*entity.Comment, error) {
	row := r.db.QueryRow(ctx, `INSERT INTO comments (id,issue_id,parent_id,author_id,body) VALUES ($1,$2,$3,$4,$5) RETURNING id,issue_id,parent_id,author_id,body,created_at`, uuid.NewString(), issueID, parentID, authorID, body)
	return scanComment(row)
}

func (r *Repository) ListComments(ctx context.Context, issueID string) ([]entity.Comment, error) {
	rows, err := r.db.Query(ctx, `SELECT id,issue_id,parent_id,author_id,body,created_at FROM comments WHERE issue_id=$1 ORDER BY created_at ASC`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.Comment
	for rows.Next() {
		var c entity.Comment
		if err := rows.Scan(&c.ID, &c.IssueID, &c.ParentID, &c.AuthorID, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Repository) AddIssueWatcher(ctx context.Context, issueID, userID string) error {
	_, err := r.db.Exec(ctx, `INSERT INTO issue_watchers (issue_id,user_id) VALUES ($1,$2) ON CONFLICT (issue_id,user_id) DO NOTHING`, issueID, userID)
	return err
}

func (r *Repository) RemoveIssueWatcher(ctx context.Context, issueID, userID string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM issue_watchers WHERE issue_id=$1 AND user_id=$2`, issueID, userID)
	return err
}

func (r *Repository) ListIssueWatcherIDs(ctx context.Context, issueID string) ([]string, error) {
	rows, err := r.db.Query(ctx, `SELECT user_id FROM issue_watchers WHERE issue_id=$1`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (r *Repository) CreateNotification(ctx context.Context, in domainrepo.NotificationInput) error {
	meta := in.Metadata
	if !json.Valid([]byte(meta)) {
		meta = "{}"
	}
	_, err := r.db.Exec(ctx, `INSERT INTO notifications (id,user_id,project_id,issue_id,type,message,metadata) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		uuid.NewString(), in.UserID, in.ProjectID, in.IssueID, in.Type, in.Message, meta)
	return err
}

func (r *Repository) ListNotifications(ctx context.Context, userID string, limit, offset int) ([]entity.Notification, error) {
	if limit == 0 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `SELECT id,user_id,project_id,issue_id,type,message,metadata,is_read,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.Notification
	for rows.Next() {
		var n entity.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.ProjectID, &n.IssueID, &n.Type, &n.Message, &n.Metadata, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (r *Repository) ListNotificationsCursor(ctx context.Context, userID string, limit int, cursor string) ([]entity.Notification, string, error) {
	if limit == 0 {
		limit = 20
	}
	q := `SELECT id,user_id,project_id,issue_id,type,message,metadata,is_read,created_at FROM notifications WHERE user_id=$1`
	args := []any{userID}
	if cursor != "" {
		ts, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		q += ` AND (created_at < $2 OR (created_at = $2 AND id < $3))`
		args = append(args, ts, id)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT $` + fmt.Sprintf("%d", len(args)+1)
	args = append(args, limit)
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []entity.Notification
	for rows.Next() {
		var n entity.Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.ProjectID, &n.IssueID, &n.Type, &n.Message, &n.Metadata, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, "", err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		last := out[len(out)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	return out, next, nil
}

func (r *Repository) MarkNotificationRead(ctx context.Context, notificationID, userID string) error {
	_, err := r.db.Exec(ctx, `UPDATE notifications SET is_read=TRUE WHERE id=$1 AND user_id=$2`, notificationID, userID)
	return err
}

func (r *Repository) ListActivity(ctx context.Context, projectID string, limit, offset int) ([]entity.ActivityLog, error) {
	if limit == 0 {
		limit = 20
	}
	rows, err := r.db.Query(ctx, `SELECT id,project_id,issue_id,actor_id,event_type,metadata,created_at FROM activity_logs WHERE project_id=$1 ORDER BY created_at DESC LIMIT $2 OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.ActivityLog
	for rows.Next() {
		var a entity.ActivityLog
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.IssueID, &a.ActorID, &a.EventType, &a.Metadata, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *Repository) ListActivityCursor(ctx context.Context, projectID string, limit int, cursor string) ([]entity.ActivityLog, string, error) {
	if limit == 0 {
		limit = 20
	}
	q := `SELECT id,project_id,issue_id,actor_id,event_type,metadata,created_at FROM activity_logs WHERE project_id=$1`
	args := []any{projectID}
	if cursor != "" {
		ts, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		q += ` AND (created_at < $2 OR (created_at = $2 AND id < $3))`
		args = append(args, ts, id)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT $` + fmt.Sprintf("%d", len(args)+1)
	args = append(args, limit)
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	var out []entity.ActivityLog
	for rows.Next() {
		var a entity.ActivityLog
		if err := rows.Scan(&a.ID, &a.ProjectID, &a.IssueID, &a.ActorID, &a.EventType, &a.Metadata, &a.CreatedAt); err != nil {
			return nil, "", err
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) == limit {
		last := out[len(out)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	return out, next, nil
}

func (r *Repository) SearchIssues(ctx context.Context, f domainrepo.IssueFilter) ([]entity.Issue, error) {
	if f.Limit == 0 {
		f.Limit = 20
	}
	q := `SELECT DISTINCT i.id,i.project_id,i.issue_number,i.issue_key,i.type,i.parent_id,i.title,i.description,i.status,i.priority,i.assignee_id,i.reporter_id,i.sprint_id,i.version,i.created_at,i.updated_at FROM issues i LEFT JOIN comments c ON c.issue_id = i.id WHERE i.project_id=$1`
	args := []any{f.ProjectID}
	i := 2
	if f.Query != "" {
		q += fmt.Sprintf(" AND (i.title ILIKE $%d OR i.description ILIKE $%d OR c.body ILIKE $%d)", i, i+1, i+2)
		like := "%" + f.Query + "%"
		args = append(args, like, like, like)
		i += 3
	}
	if f.Status != "" {
		q += fmt.Sprintf(" AND i.status=$%d", i)
		args = append(args, f.Status)
		i++
	}
	if f.AssigneeID != "" {
		q += fmt.Sprintf(" AND i.assignee_id=$%d", i)
		args = append(args, f.AssigneeID)
		i++
	}
	if f.Type != "" {
		q += fmt.Sprintf(" AND i.type=$%d", i)
		args = append(args, f.Type)
		i++
	}
	q += fmt.Sprintf(" ORDER BY i.updated_at DESC LIMIT $%d OFFSET $%d", i, i+1)
	args = append(args, f.Limit, f.Offset)
	return r.queryIssues(ctx, q, args...)
}

func (r *Repository) SearchIssuesCursor(ctx context.Context, f domainrepo.IssueFilter, cursor string) ([]entity.Issue, string, error) {
	if f.Limit == 0 {
		f.Limit = 20
	}
	q := `SELECT DISTINCT i.id,i.project_id,i.issue_number,i.issue_key,i.type,i.parent_id,i.title,i.description,i.status,i.priority,i.assignee_id,i.reporter_id,i.sprint_id,i.version,i.created_at,i.updated_at FROM issues i LEFT JOIN comments c ON c.issue_id = i.id WHERE i.project_id=$1`
	args := []any{f.ProjectID}
	i := 2
	if f.Query != "" {
		q += fmt.Sprintf(" AND (i.title ILIKE $%d OR i.description ILIKE $%d OR c.body ILIKE $%d)", i, i+1, i+2)
		like := "%" + f.Query + "%"
		args = append(args, like, like, like)
		i += 3
	}
	if f.Status != "" {
		q += fmt.Sprintf(" AND i.status=$%d", i)
		args = append(args, f.Status)
		i++
	}
	if f.AssigneeID != "" {
		q += fmt.Sprintf(" AND i.assignee_id=$%d", i)
		args = append(args, f.AssigneeID)
		i++
	}
	if f.Type != "" {
		q += fmt.Sprintf(" AND i.type=$%d", i)
		args = append(args, f.Type)
		i++
	}
	if cursor != "" {
		ts, id, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", err
		}
		q += fmt.Sprintf(" AND (i.updated_at < $%d OR (i.updated_at = $%d AND i.id < $%d))", i, i, i+1)
		args = append(args, ts, id)
		i += 2
	}
	q += fmt.Sprintf(" ORDER BY i.updated_at DESC, i.id DESC LIMIT $%d", i)
	args = append(args, f.Limit)

	items, err := r.queryIssues(ctx, q, args...)
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(items) == f.Limit {
		last := items[len(items)-1]
		next = encodeCursor(last.UpdatedAt, last.ID)
	}
	return items, next, nil
}

func (r *Repository) InsertActivity(ctx context.Context, in domainrepo.ActivityInput) error {
	meta := in.Metadata
	if !json.Valid([]byte(meta)) {
		meta = "{}"
	}
	_, err := r.db.Exec(ctx, `INSERT INTO activity_logs (id,project_id,issue_id,actor_id,event_type,metadata) VALUES ($1,$2,$3,$4,$5,$6)`,
		uuid.NewString(), in.ProjectID, in.IssueID, in.ActorID, in.EventType, meta)
	return err
}

func (r *Repository) queryIssues(ctx context.Context, q string, args ...any) ([]entity.Issue, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.Issue
	for rows.Next() {
		var it entity.Issue
		if err := rows.Scan(&it.ID, &it.ProjectID, &it.IssueNumber, &it.IssueKey, &it.Type, &it.ParentID, &it.Title, &it.Description, &it.Status, &it.Priority, &it.AssigneeID, &it.ReporterID, &it.SprintID, &it.Version, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

type scanner interface{ Scan(dest ...any) error }

func scanIssue(row scanner) (*entity.Issue, error) {
	var it entity.Issue
	if err := row.Scan(&it.ID, &it.ProjectID, &it.IssueNumber, &it.IssueKey, &it.Type, &it.ParentID, &it.Title, &it.Description, &it.Status, &it.Priority, &it.AssigneeID, &it.ReporterID, &it.SprintID, &it.Version, &it.CreatedAt, &it.UpdatedAt); err != nil {
		return nil, err
	}
	return &it, nil
}
func scanSprint(row scanner) (*entity.Sprint, error) {
	var s entity.Sprint
	if err := row.Scan(&s.ID, &s.ProjectID, &s.Name, &s.StartDate, &s.EndDate, &s.State, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}
func scanComment(row scanner) (*entity.Comment, error) {
	var c entity.Comment
	if err := row.Scan(&c.ID, &c.IssueID, &c.ParentID, &c.AuthorID, &c.Body, &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

var _ domainrepo.Repository = (*Repository)(nil)
var _ = sql.ErrNoRows

func encodeCursor(ts time.Time, id string) string {
	raw := ts.UTC().Format(time.RFC3339Nano) + "|" + id
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeCursor(cursor string) (time.Time, string, error) {
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", err
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", errors.New("invalid cursor")
	}
	ts, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, "", err
	}
	return ts, parts[1], nil
}
