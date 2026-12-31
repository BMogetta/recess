package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/recess/services/user-service/internal/store"
)

type mockFeedback struct {
	entry store.Feedback
	shot  store.FeedbackScreenshot
}

func (m *mockStore) CreateFeedback(_ context.Context, p store.CreateFeedbackParams) (store.Feedback, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	fb := store.Feedback{
		ID:            uuid.New(),
		PlayerID:      p.PlayerID,
		Category:      p.Category,
		Description:   p.Description,
		AppVersion:    p.AppVersion,
		Route:         p.Route,
		HasScreenshot: p.Screenshot != nil,
		Status:        store.FeedbackStatusNew,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	m.feedback = append(m.feedback, mockFeedback{
		entry: fb,
		shot:  store.FeedbackScreenshot{Data: p.Screenshot, ContentType: p.ScreenshotType},
	})
	return fb, nil
}

func (m *mockStore) ListFeedback(_ context.Context, status store.FeedbackStatus, _, _ int) ([]store.Feedback, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.Feedback
	for i := len(m.feedback) - 1; i >= 0; i-- {
		if status == "" || m.feedback[i].entry.Status == status {
			out = append(out, m.feedback[i].entry)
		}
	}
	return out, nil
}

func (m *mockStore) GetFeedbackScreenshot(_ context.Context, id uuid.UUID) (store.FeedbackScreenshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range m.feedback {
		if f.entry.ID == id && f.shot.Data != nil {
			return f.shot, nil
		}
	}
	return store.FeedbackScreenshot{}, store.ErrNotFound
}

func (m *mockStore) SetFeedbackStatus(_ context.Context, id uuid.UUID, status store.FeedbackStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.feedback {
		if m.feedback[i].entry.ID == id {
			m.feedback[i].entry.Status = status
			return nil
		}
	}
	return store.ErrNotFound
}
