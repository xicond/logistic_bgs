package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"logistic_bgs/apps/auth/dtos"
	"logistic_bgs/apps/auth/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUserService struct {
	listFn        func(ctx context.Context, filter dtos.UserFilter) (*dtos.UserPagination, error)
	getByIDFn     func(ctx context.Context, id uint) (*dtos.UserResponse, error)
	createFn      func(ctx context.Context, dto dtos.CreateUserDTO) (*dtos.UserResponse, error)
	updateFn      func(ctx context.Context, id uint, dto dtos.UpdateUserDTO) (*dtos.UserResponse, error)
	deleteFn      func(ctx context.Context, id uint) error
	assignRolesFn func(ctx context.Context, id uint, roleIDs []uint) (*dtos.UserResponse, error)
}

func (m *mockUserService) List(ctx context.Context, filter dtos.UserFilter) (*dtos.UserPagination, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return &dtos.UserPagination{}, nil
}

func (m *mockUserService) GetByID(ctx context.Context, id uint) (*dtos.UserResponse, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockUserService) Create(ctx context.Context, dto dtos.CreateUserDTO) (*dtos.UserResponse, error) {
	if m.createFn != nil {
		return m.createFn(ctx, dto)
	}
	return nil, nil
}

func (m *mockUserService) Update(ctx context.Context, id uint, dto dtos.UpdateUserDTO) (*dtos.UserResponse, error) {
	if m.updateFn != nil {
		return m.updateFn(ctx, id, dto)
	}
	return nil, nil
}

func (m *mockUserService) Delete(ctx context.Context, id uint) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

func (m *mockUserService) AssignRoles(ctx context.Context, id uint, roleIDs []uint) (*dtos.UserResponse, error) {
	if m.assignRolesFn != nil {
		return m.assignRolesFn(ctx, id, roleIDs)
	}
	return nil, nil
}

func setupUserTestRouter(svc services.UserService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewUserHandler(svc)
	r.GET("/users", h.List)
	r.GET("/users/:id", h.Get)
	r.POST("/users", h.Create)
	r.PATCH("/users/:id", h.Update)
	r.DELETE("/users/:id", h.Delete)
	r.PUT("/users/:id/roles", h.AssignRoles)
	return r
}

func TestUserHandler_ListAndGet(t *testing.T) {
	svc := &mockUserService{
		listFn: func(ctx context.Context, filter dtos.UserFilter) (*dtos.UserPagination, error) {
			assert.Equal(t, 2, filter.Page)
			assert.Equal(t, 20, filter.Limit)
			assert.Equal(t, "alice", filter.Search)
			return &dtos.UserPagination{
				Items: []dtos.UserResponse{{ID: 1, Username: "alice"}},
				Total: 1,
				Page:  2,
				Limit: 20,
			}, nil
		},
		getByIDFn: func(ctx context.Context, id uint) (*dtos.UserResponse, error) {
			if id == 99 {
				return nil, services.ErrUserNotFound
			}
			return &dtos.UserResponse{ID: id, Username: "alice"}, nil
		},
	}
	router := setupUserTestRouter(svc)

	req := httptest.NewRequest(http.MethodGet, "/users?page=2&limit=20&search=alice", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)

	reqNotFound := httptest.NewRequest(http.MethodGet, "/users/99", nil)
	wNotFound := httptest.NewRecorder()
	router.ServeHTTP(wNotFound, reqNotFound)
	assert.Equal(t, http.StatusNotFound, wNotFound.Code)

	reqInvalid := httptest.NewRequest(http.MethodGet, "/users/invalid", nil)
	wInvalid := httptest.NewRecorder()
	router.ServeHTTP(wInvalid, reqInvalid)
	assert.Equal(t, http.StatusBadRequest, wInvalid.Code)
}

func TestUserHandler_Create(t *testing.T) {
	t.Run("missing username and password returns 400", func(t *testing.T) {
		router := setupUserTestRouter(&mockUserService{})
		body := []byte(`{"full_name":"Alice"}`)
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("duplicate username returns 400", func(t *testing.T) {
		svc := &mockUserService{
			createFn: func(ctx context.Context, dto dtos.CreateUserDTO) (*dtos.UserResponse, error) {
				return nil, services.ErrUsernameTaken
			},
		}
		router := setupUserTestRouter(svc)
		body := []byte(`{"username":"alice","password":"secret123"}`)
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("valid payload returns 201", func(t *testing.T) {
		svc := &mockUserService{
			createFn: func(ctx context.Context, dto dtos.CreateUserDTO) (*dtos.UserResponse, error) {
				assert.Equal(t, "alice", dto.Username)
				return &dtos.UserResponse{ID: 1, Username: dto.Username, FullName: dto.FullName}, nil
			},
		}
		router := setupUserTestRouter(svc)
		body := []byte(`{"username":"alice","password":"secret123","full_name":"Alice","role_ids":[2]}`)
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, http.StatusCreated, w.Code)

		var resp map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, true, resp["status"])
	})
}

func TestUserHandler_UpdateDeleteAndAssignRoles(t *testing.T) {
	t.Run("update missing user returns 404", func(t *testing.T) {
		svc := &mockUserService{
			updateFn: func(ctx context.Context, id uint, dto dtos.UpdateUserDTO) (*dtos.UserResponse, error) {
				return nil, services.ErrUserNotFound
			},
		}
		router := setupUserTestRouter(svc)
		body := []byte(`{"full_name":"Bob"}`)
		req := httptest.NewRequest(http.MethodPatch, "/users/99", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("delete default admin returns 400", func(t *testing.T) {
		svc := &mockUserService{
			deleteFn: func(ctx context.Context, id uint) error {
				return services.ErrCannotDeleteAdmin
			},
		}
		router := setupUserTestRouter(svc)
		req := httptest.NewRequest(http.MethodDelete, "/users/1", nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("assign roles succeeds with 200", func(t *testing.T) {
		svc := &mockUserService{
			assignRolesFn: func(ctx context.Context, id uint, roleIDs []uint) (*dtos.UserResponse, error) {
				assert.Equal(t, uint(2), id)
				assert.Equal(t, []uint{1, 3}, roleIDs)
				return &dtos.UserResponse{ID: 2, Username: "bob"}, nil
			},
		}
		router := setupUserTestRouter(svc)
		body := []byte(`{"role_ids":[1,3]}`)
		req := httptest.NewRequest(http.MethodPut, "/users/2/roles", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}
