package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type FeedbackKind string

const (
	FeedbackKindText  FeedbackKind = "text"
	FeedbackKindPhoto FeedbackKind = "photo"
	FeedbackKindVideo FeedbackKind = "video"
)

type Feedback struct {
	ID           int64
	ExchangeID   int64
	AssignmentID int64
	Kind         FeedbackKind
	Text         string
	FileID       string
	CreatedAt    time.Time
	PublishedAt  *time.Time

	ChildName  string
	ParentName string
}

func (s *Store) AddFeedback(ctx context.Context, exchangeID, assignmentID int64, kind FeedbackKind, text, fileID string, now time.Time) (Feedback, error) {
	switch kind {
	case FeedbackKindText:
		if text == "" {
			return Feedback{}, fmt.Errorf("add feedback: %s kind requires text", kind)
		}
		if fileID != "" {
			return Feedback{}, fmt.Errorf("add feedback: %s kind must not have a file", kind)
		}
	case FeedbackKindPhoto, FeedbackKindVideo:
		if fileID == "" {
			return Feedback{}, fmt.Errorf("add feedback: %s kind requires a file", kind)
		}
	default:
		return Feedback{}, fmt.Errorf("add feedback: unknown kind %q", kind)
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO feedback (exchange_id, assignment_id, kind, text, file_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		exchangeID, assignmentID, kind, text, fileID, now.UTC())
	if err != nil {
		return Feedback{}, fmt.Errorf("add feedback: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Feedback{}, fmt.Errorf("add feedback: %w", err)
	}
	return s.FeedbackByID(ctx, id)
}

const feedbackSelect = `
	SELECT f.id, f.exchange_id, f.assignment_id, f.kind, f.text, f.file_id, f.created_at, f.published_at,
		CONCAT(c.first_name, ' ', c.last_name), CONCAT(p.first_name, ' ', p.last_name)
	FROM feedback f
	JOIN assignments a ON a.id = f.assignment_id
	JOIN children c ON c.id = a.child_id
	JOIN users p ON p.id = c.parent_user_id`

func scanFeedback(row interface{ Scan(...any) error }) (Feedback, error) {
	var f Feedback
	var published sql.NullTime
	err := row.Scan(&f.ID, &f.ExchangeID, &f.AssignmentID, &f.Kind, &f.Text, &f.FileID, &f.CreatedAt, &published,
		&f.ChildName, &f.ParentName)
	if err != nil {
		return Feedback{}, err
	}
	f.PublishedAt = nullTime(published)
	return f, nil
}

func (s *Store) FeedbackByExchange(ctx context.Context, exchangeID int64) ([]Feedback, error) {
	rows, err := s.db.QueryContext(ctx, feedbackSelect+" WHERE f.exchange_id = ? ORDER BY f.created_at, f.id", exchangeID)
	if err != nil {
		return nil, fmt.Errorf("feedback by exchange: %w", err)
	}
	defer rows.Close()
	var out []Feedback
	for rows.Next() {
		f, err := scanFeedback(rows)
		if err != nil {
			return nil, fmt.Errorf("scan feedback: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) FeedbackByID(ctx context.Context, id int64) (Feedback, error) {
	f, err := scanFeedback(s.db.QueryRowContext(ctx, feedbackSelect+" WHERE f.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Feedback{}, ErrNotFound
	}
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback: %w", err)
	}
	return f, nil
}

func (s *Store) SetFeedbackPublished(ctx context.Context, id int64, published bool, now time.Time) error {
	var at any
	if published {
		at = now.UTC()
	}
	ok, err := s.exec1(ctx, "publish feedback", `UPDATE feedback SET published_at = ? WHERE id = ?`, at, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}
