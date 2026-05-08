package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"project-management-platform/internal/domain/entity"
	domainrepo "project-management-platform/internal/domain/repository"
	"project-management-platform/internal/service"
	httpmw "project-management-platform/internal/transport/http/middleware"
)

type Handler struct {
	svc     *service.Service
	authSvc *service.AuthService
}

func New(svc *service.Service, authSvc *service.AuthService) *Handler {
	return &Handler{svc: svc, authSvc: authSvc}
}

func (h *Handler) Health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) CreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Key  string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.Key == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "name and key are required", nil)
		return
	}
	p, err := h.svc.CreateProject(r.Context(), httpmw.UserIDFromContext(r.Context()), req.Name, req.Key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_PROJECT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" || req.DisplayName == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "email, display_name, password are required", nil)
		return
	}
	u, token, err := h.authSvc.Register(r.Context(), req.Email, req.DisplayName, req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "REGISTER_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "token": token})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "email, password are required", nil)
		return
	}
	u, token, err := h.authSvc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "LOGIN_FAILED", "invalid credentials", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "token": token})
}

func (h *Handler) GetBoard(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "id")
	board, err := h.svc.GetBoard(r.Context(), projectID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "GET_BOARD_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, board)
}

func (h *Handler) CreateIssue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Type        string  `json:"type"`
		ParentID    *string `json:"parent_id"`
		Priority    string  `json:"priority"`
		AssigneeID  *string `json:"assignee_id"`
		SprintID    *string `json:"sprint_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Title == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "title is required", nil)
		return
	}
	if req.Priority == "" {
		req.Priority = "medium"
	}
	projectID := chi.URLParam(r, "id")
	it, err := h.svc.CreateIssue(r.Context(), domainrepo.CreateIssueInput{
		ProjectID: projectID, Type: req.Type, ParentID: req.ParentID, Title: req.Title, Description: req.Description, Priority: req.Priority,
		AssigneeID: req.AssigneeID, ReporterID: httpmw.UserIDFromContext(r.Context()), SprintID: req.SprintID,
	})
	if err != nil {
		if vErr, ok := service.IsValidationError(err); ok {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_ISSUE", vErr.Message, vErr.Details)
			return
		}
		writeError(w, http.StatusInternalServerError, "CREATE_ISSUE_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, it)
}

func (h *Handler) UpdateIssue(w http.ResponseWriter, r *http.Request) {
	issueID := chi.URLParam(r, "id")
	var req domainrepo.UpdateIssueInput
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid body", nil)
		return
	}
	if req.Title == nil && req.Description == nil && req.Priority == nil && req.AssigneeID == nil && req.SprintID == nil {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "at least one of title, description, priority, assignee_id, sprint_id is required", nil)
		return
	}
	it, err := h.svc.UpdateIssue(r.Context(), issueID, httpmw.UserIDFromContext(r.Context()), req)
	if err != nil {
		var c *domainrepo.VersionConflictError
		if errors.As(err, &c) {
			writeError(w, http.StatusConflict, "VERSION_CONFLICT", "stale version; refetch issue and retry", map[string]any{"current": c.Current})
			return
		}
		writeError(w, http.StatusInternalServerError, "UPDATE_ISSUE_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (h *Handler) ListIssues(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "id")
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	items, err := h.svc.ListIssues(r.Context(), projectID, domainrepo.IssueFilter{
		Status: r.URL.Query().Get("status"), AssigneeID: r.URL.Query().Get("assignee_id"),
		SprintID: r.URL.Query().Get("sprint_id"), Type: r.URL.Query().Get("type"), Limit: limit, Offset: offset,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ISSUES_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) TransitionIssue(w http.ResponseWriter, r *http.Request) {
	issueID := chi.URLParam(r, "id")
	var req struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Status == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "status is required", nil)
		return
	}
	it, err := h.svc.TransitionIssue(r.Context(), issueID, req.Status, httpmw.UserIDFromContext(r.Context()))
	if err != nil {
		if vErr, ok := service.IsValidationError(err); ok {
			writeError(w, http.StatusUnprocessableEntity, "INVALID_TRANSITION", vErr.Message, vErr.Details)
			return
		}
		writeError(w, http.StatusInternalServerError, "TRANSITION_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, it)
}

func (h *Handler) CreateSprint(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "id")
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "name is required", nil)
		return
	}
	sp, err := h.svc.CreateSprint(r.Context(), projectID, req.Name, httpmw.UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "CREATE_SPRINT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, sp)
}

func (h *Handler) StartSprint(w http.ResponseWriter, r *http.Request) {
	sp, err := h.svc.StartSprint(r.Context(), chi.URLParam(r, "id"), httpmw.UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "START_SPRINT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (h *Handler) ListSprints(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	items, err := h.svc.ListSprints(r.Context(), chi.URLParam(r, "id"), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_SPRINTS_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) UpdateSprint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "name is required", nil)
		return
	}
	sp, err := h.svc.UpdateSprint(r.Context(), chi.URLParam(r, "id"), req.Name, httpmw.UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "UPDATE_SPRINT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (h *Handler) DeleteSprint(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteSprint(r.Context(), chi.URLParam(r, "id"), httpmw.UserIDFromContext(r.Context())); err != nil {
		writeError(w, http.StatusInternalServerError, "DELETE_SPRINT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) CompleteSprint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		NextSprintID string `json:"next_sprint_id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	sp, err := h.svc.CompleteSprint(r.Context(), chi.URLParam(r, "id"), req.NextSprintID, httpmw.UserIDFromContext(r.Context()))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "COMPLETE_SPRINT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, sp)
}

func (h *Handler) AddComment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Body     string  `json:"body"`
		ParentID *string `json:"parent_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Body == "" {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "body is required", nil)
		return
	}
	c, err := h.svc.AddComment(r.Context(), chi.URLParam(r, "id"), req.ParentID, httpmw.UserIDFromContext(r.Context()), req.Body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "ADD_COMMENT_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (h *Handler) ListComments(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListComments(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_COMMENTS_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *Handler) WatchIssue(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.WatchIssue(r.Context(), chi.URLParam(r, "id"), httpmw.UserIDFromContext(r.Context())); err != nil {
		writeError(w, http.StatusInternalServerError, "WATCH_ISSUE_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) UnwatchIssue(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.UnwatchIssue(r.Context(), chi.URLParam(r, "id"), httpmw.UserIDFromContext(r.Context())); err != nil {
		writeError(w, http.StatusInternalServerError, "UNWATCH_ISSUE_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" || offset == 0 {
		items, nextCursor, err := h.svc.ListNotificationsCursor(r.Context(), httpmw.UserIDFromContext(r.Context()), limit, cursor)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "LIST_NOTIFICATIONS_FAILED", err.Error(), nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":       items,
			"next_cursor": nextCursor,
		})
		return
	}
	items, err := h.svc.ListNotifications(r.Context(), httpmw.UserIDFromContext(r.Context()), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_NOTIFICATIONS_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": "",
	})
}

func (h *Handler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.MarkNotificationRead(r.Context(), chi.URLParam(r, "id"), httpmw.UserIDFromContext(r.Context())); err != nil {
		writeError(w, http.StatusInternalServerError, "MARK_NOTIFICATION_READ_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) ListActivity(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	cursor := r.URL.Query().Get("cursor")
	if cursor != "" || offset == 0 {
		items, nextCursor, err := h.svc.ListActivityCursor(r.Context(), chi.URLParam(r, "id"), limit, cursor)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "LIST_ACTIVITY_FAILED", err.Error(), nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":       items,
			"next_cursor": nextCursor,
		})
		return
	}
	items, err := h.svc.ListActivity(r.Context(), chi.URLParam(r, "id"), limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "LIST_ACTIVITY_FAILED", err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": "",
	})
}

func (h *Handler) SearchIssues(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	cursor := r.URL.Query().Get("cursor")
	filter := domainrepo.IssueFilter{
		ProjectID:  r.URL.Query().Get("project_id"),
		Query:      r.URL.Query().Get("q"),
		Status:     r.URL.Query().Get("status"),
		AssigneeID: r.URL.Query().Get("assignee_id"),
		Type:       r.URL.Query().Get("type"),
		Limit:      limit,
		Offset:     offset,
	}
	if cursor != "" || offset == 0 {
		items, nextCursor, err := h.svc.SearchIssuesCursor(r.Context(), filter, cursor)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "SEARCH_FAILED", err.Error(), nil)
			return
		}
		if items == nil {
			items = []entity.Issue{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items":       items,
			"next_cursor": nextCursor,
		})
		return
	}
	items, err := h.svc.SearchIssues(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "SEARCH_FAILED", err.Error(), nil)
		return
	}
	if items == nil {
		items = []entity.Issue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": "",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string, details map[string]any) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": msg,
			"details": details,
		},
	})
}
