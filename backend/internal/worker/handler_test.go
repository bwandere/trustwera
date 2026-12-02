package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"trustwera/internal/auth"
)

type mockRepository struct {
	createFunc     func(ctx context.Context, profile *WorkerProfile, skillIDs []int64) (int64, error)
	getByIDFunc    func(ctx context.Context, id int64) (*WorkerProfile, error)
	listFunc       func(ctx context.Context, filters WorkerFilters) ([]WorkerProfile, error)
	updateFunc     func(ctx context.Context, id int64, profile *WorkerProfile, skillIDs []int64) error
	listSkillsFunc func(ctx context.Context) ([]Skill, error)
}

func (m *mockRepository) Create(ctx context.Context, profile *WorkerProfile, skillIDs []int64) (int64, error) {
	if m.createFunc != nil {
		return m.createFunc(ctx, profile, skillIDs)
	}
	return 0, errors.New("not implemented")
}

func (m *mockRepository) GetByID(ctx context.Context, id int64) (*WorkerProfile, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}
	return nil, errors.New("not implemented")
}

func (m *mockRepository) List(ctx context.Context, filters WorkerFilters) ([]WorkerProfile, error) {
	if m.listFunc != nil {
		return m.listFunc(ctx, filters)
	}
	return nil, errors.New("not implemented")
}

func (m *mockRepository) Update(ctx context.Context, id int64, profile *WorkerProfile, skillIDs []int64) error {
	if m.updateFunc != nil {
		return m.updateFunc(ctx, id, profile, skillIDs)
	}
	return errors.New("not implemented")
}

func (m *mockRepository) ListSkills(ctx context.Context) ([]Skill, error) {
	if m.listSkillsFunc != nil {
		return m.listSkillsFunc(ctx)
	}
	return []Skill{
		{ID: 1, Name: "electrician", Category: "skilled"},
		{ID: 2, Name: "plumber", Category: "skilled"},
	}, nil
}

func TestEscapeLikePattern(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Kisumu", "Kisumu"},
		{"Kisumu%", `Kisumu\%`},
		{"Kisu_mu", `Kisu\_mu`},
		{`Kisu\mu`, `Kisu\\mu`},
		{`100%_clean\`, `100\%\_clean\\`},
	}
	for _, tc := range tests {
		got := EscapeLikePattern(tc.input)
		if got != tc.want {
			t.Errorf("EscapeLikePattern(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestHandler_ListFilters(t *testing.T) {
	t.Run("verified=true parsed correctly", func(t *testing.T) {
		var capturedFilters WorkerFilters
		repo := &mockRepository{
			listFunc: func(ctx context.Context, filters WorkerFilters) ([]WorkerProfile, error) {
				capturedFilters = filters
				return []WorkerProfile{
					{ID: 1, FullName: "Verified Fundi", IsVerified: true},
				}, nil
			},
		}
		handler := NewHandler(NewService(repo))

		req := httptest.NewRequest(http.MethodGet, "/api/workers?verified=true", nil)
		rec := httptest.NewRecorder()
		handler.List(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		if capturedFilters.Verified == nil || !*capturedFilters.Verified {
			t.Fatalf("expected verified filter to be true")
		}
	})

	t.Run("never returns phone number in worker list", func(t *testing.T) {
		phone := "+254712345678"
		repo := &mockRepository{
			listFunc: func(ctx context.Context, filters WorkerFilters) ([]WorkerProfile, error) {
				return []WorkerProfile{
					{ID: 1, FullName: "Fundi John", Phone: &phone, IsVerified: true},
				}, nil
			},
		}
		handler := NewHandler(NewService(repo))

		req := httptest.NewRequest(http.MethodGet, "/api/workers", nil)
		rec := httptest.NewRecorder()
		handler.List(rec, req)

		if strings.Contains(rec.Body.String(), "+254712345678") {
			t.Errorf("worker list must never contain phone number: %s", rec.Body.String())
		}
	})

	t.Run("invalid verified parameter returns 400", func(t *testing.T) {
		handler := NewHandler(NewService(&mockRepository{}))
		req := httptest.NewRequest(http.MethodGet, "/api/workers?verified=notabool", nil)
		rec := httptest.NewRecorder()
		handler.List(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for bad verified param, got %d", rec.Code)
		}
	})
}

func TestHandler_GetByID(t *testing.T) {
	phone := "+254712345678"
	repo := &mockRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*WorkerProfile, error) {
			if id == 42 {
				return &WorkerProfile{
					ID:           42,
					UserID:       1,
					FullName:     "Fundi John",
					Phone:        &phone,
					LocationArea: "Kisumu",
					IsVerified:   true,
				}, nil
			}
			return nil, ErrNotFound
		},
	}
	handler := NewHandler(NewService(repo))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workers/{id}", handler.GetByID)

	t.Run("never leaks phone in profile get", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/workers/42", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), "+254712345678") {
			t.Errorf("profile GET must never contain phone number: %s", rec.Body.String())
		}
	})

	t.Run("returns 404 for missing worker", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/workers/999", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestHandler_Skills(t *testing.T) {
	repo := &mockRepository{
		listSkillsFunc: func(ctx context.Context) ([]Skill, error) {
			return []Skill{
				{ID: 1, Name: "electrician", Category: "skilled"},
				{ID: 2, Name: "cleaner", Category: "casual"},
			}, nil
		},
	}
	handler := NewHandler(NewService(repo))

	req := httptest.NewRequest(http.MethodGet, "/api/skills", nil)
	rec := httptest.NewRecorder()
	handler.Skills(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var skills []Skill
	if err := json.Unmarshal(rec.Body.Bytes(), &skills); err != nil {
		t.Fatalf("failed to parse skills: %v", err)
	}
	if len(skills) != 2 || skills[0].Name != "electrician" {
		t.Errorf("unexpected skills: %+v", skills)
	}
}

func TestHandler_Contact(t *testing.T) {
	phone := "+254712345678"
	repo := &mockRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*WorkerProfile, error) {
			if id == 10 {
				return &WorkerProfile{
					ID:       10,
					FullName: "Fundi Alice",
					Phone:    &phone,
				}, nil
			}
			return nil, ErrNotFound
		},
	}
	handler := NewHandler(NewService(repo))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workers/{id}/contact", handler.Contact)

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/workers/10/contact", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("authenticated returns phone and whatsapp_url", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/workers/10/contact", nil)
		req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 1, Role: auth.RoleClient}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		var c ContactInfo
		if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
			t.Fatalf("failed to decode contact: %v", err)
		}
		if c.Phone != phone || c.WhatsAppURL != "https://wa.me/254712345678" {
			t.Errorf("unexpected contact info: %+v", c)
		}
	})

	t.Run("non-existent worker returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/workers/999/contact", nil)
		req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 1, Role: auth.RoleClient}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestHandler_Update(t *testing.T) {
	phone := "+254712345678"
	repo := &mockRepository{
		getByIDFunc: func(ctx context.Context, id int64) (*WorkerProfile, error) {
			if id == 10 {
				return &WorkerProfile{
					ID:           10,
					UserID:       42,
					FullName:     "Owner Bob",
					Phone:        &phone,
					LocationArea: "Kisumu",
				}, nil
			}
			return nil, ErrNotFound
		},
		updateFunc: func(ctx context.Context, id int64, profile *WorkerProfile, skillIDs []int64) error {
			return nil
		},
	}
	handler := NewHandler(NewService(repo))
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/workers/{id}", handler.Update)

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/api/workers/10", bytes.NewBufferString(`{}`))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("non-owner returns 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/api/workers/10", bytes.NewBufferString(`{}`))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 99, Role: auth.RoleWorker}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", rec.Code)
		}
	})

	t.Run("owner update succeeds", func(t *testing.T) {
		body := `{"location_area":"Kisumu East","skill_ids":[1]}`
		req := httptest.NewRequest(http.MethodPut, "/api/workers/10", bytes.NewBufferString(body))
		req = req.WithContext(auth.WithUser(req.Context(), &auth.User{ID: 42, Role: auth.RoleWorker}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}
