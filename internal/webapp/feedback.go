package webapp

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/svesialou/kids-gift-exchange-bot/internal/store"
)

type feedbackJSON struct {
	ID           int64  `json:"id"`
	ExchangeID   int64  `json:"exchange_id"`
	AssignmentID int64  `json:"assignment_id"`
	Kind         string `json:"kind"`
	Text         string `json:"text"`
	ChildName    string `json:"child_name"`
	FromName     string `json:"from_name"`
	CreatedAt    string `json:"created_at"`
	Published    bool   `json:"published"`
	MediaURL     string `json:"media_url"`
}

func (s *Server) feedbackToJSON(f store.Feedback) feedbackJSON {
	out := feedbackJSON{
		ID:           f.ID,
		ExchangeID:   f.ExchangeID,
		AssignmentID: f.AssignmentID,
		Kind:         string(f.Kind),
		Text:         f.Text,
		ChildName:    f.ChildName,
		FromName:     f.ParentName,
		CreatedAt:    f.CreatedAt.In(s.cfg.Location).Format(localDateTime),
		Published:    f.PublishedAt != nil,
	}
	if f.Kind == store.FeedbackKindPhoto || f.Kind == store.FeedbackKindVideo {
		out.MediaURL = "/api/feedback/" + strconv.FormatInt(f.ID, 10) + "/media"
	}
	return out
}

func (s *Server) handleFeedbackMedia(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	f, err := s.store.FeedbackByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "Отзыв не найден.")
		return
	}
	if err != nil {
		s.fail(w, "feedback media", err)
		return
	}
	if f.Kind == store.FeedbackKindText {
		writeError(w, http.StatusBadRequest, "У этого отзыва нет файла.")
		return
	}
	body, err := s.admin.DownloadFile(r.Context(), f.FileID)
	if err != nil {
		slog.Error("feedback file download failed", "feedback_id", f.ID, "error", err)
		writeError(w, http.StatusBadGateway, "Не удалось загрузить файл из Telegram.")
		return
	}
	defer body.Close()
	switch f.Kind {
	case store.FeedbackKindPhoto:
		w.Header().Set("Content-Type", "image/jpeg")
	case store.FeedbackKindVideo:
		w.Header().Set("Content-Type", "video/mp4")
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = io.Copy(w, body)
}

func (s *Server) handleFeedbackPublished(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Published bool `json:"published"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	err := s.store.SetFeedbackPublished(r.Context(), id, req.Published, s.now())
	s.reply(w, "Отзыв обновлён.", err)
}
