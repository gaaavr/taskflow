package task

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/gaaavr/taskflow/internal/models"
)

// applyChanges собирает новую версию задачи и записи аудита по изменённым полям.
func (s *Service) applyChanges(
	ctx context.Context,
	current models.Task,
	userID int64,
	in UpdateInput,
) (models.Task, []models.TaskHistory, error) {
	updated := current
	var history []models.TaskHistory

	record := func(field, oldVal, newVal string) {
		history = append(history, models.TaskHistory{
			TaskID:    current.ID,
			ChangedBy: userID,
			FieldName: field,
			OldValue:  oldVal,
			NewValue:  newVal,
		})
	}

	if in.Title != nil {
		newTitle := strings.TrimSpace(*in.Title)
		if newTitle == "" {
			return updated, nil, fmt.Errorf("%w: title cannot be empty", models.ErrInvalidInput)
		}
		if newTitle != current.Title {
			record("title", current.Title, newTitle)
			updated.Title = newTitle
		}
	}

	if in.Description != nil && *in.Description != current.Description {
		record("description", current.Description, *in.Description)
		updated.Description = *in.Description
	}

	if in.Status != nil {
		if !in.Status.Valid() {
			return updated, nil, fmt.Errorf("%w: invalid status", models.ErrInvalidInput)
		}
		if *in.Status != current.Status {
			record("status", string(current.Status), string(*in.Status))
			updated.Status = *in.Status
		}
	}

	if err := s.applyAssigneeChange(ctx, &updated, current, in, record); err != nil {
		return updated, nil, err
	}

	return updated, history, nil
}

func (s *Service) applyAssigneeChange(
	ctx context.Context,
	updated *models.Task,
	current models.Task,
	in UpdateInput,
	record func(field, oldVal, newVal string),
) error {
	switch {
	case in.ClearAssignee:
		if current.AssigneeID != nil {
			record("assignee_id", assigneeStr(current.AssigneeID), "")
			updated.AssigneeID = nil
		}

	case in.AssigneeID != nil:
		if current.AssigneeID == nil || *current.AssigneeID != *in.AssigneeID {
			if err := s.assertAssignee(ctx, in.AssigneeID); err != nil {
				return err
			}
			record("assignee_id", assigneeStr(current.AssigneeID), assigneeStr(in.AssigneeID))
			updated.AssigneeID = in.AssigneeID
		}
	}

	return nil
}

func assigneeStr(id *int64) string {
	if id == nil {
		return ""
	}
	return strconv.FormatInt(*id, 10)
}
