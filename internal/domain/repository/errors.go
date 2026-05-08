package repository

import "project-management-platform/internal/domain/entity"

// VersionConflictError is returned when PATCH includes expected version that no longer matches the row.
type VersionConflictError struct {
	Current *entity.Issue
}

func (e *VersionConflictError) Error() string {
	return "issue version conflict"
}
