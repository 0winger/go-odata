package odata_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	odata "github.com/nlstn/go-odata"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// A HookError returned by a GORM hook (BeforeCreate/BeforeUpdate) must keep its status code
// (here 400) instead of being reported as 500 "Database error".

type GhItem struct {
	ID   string `json:"ID" gorm:"primaryKey" odata:"key"`
	Name string `json:"Name"`
}

func (e *GhItem) BeforeCreate(tx *gorm.DB) error {
	if e.Name == "bad" {
		return odata.NewHookError(http.StatusBadRequest, "name is not allowed")
	}
	return nil
}

func (e *GhItem) BeforeUpdate(tx *gorm.DB) error {
	if m, ok := tx.Statement.Dest.(map[string]interface{}); ok && m["Name"] == "bad" {
		return odata.NewHookError(http.StatusBadRequest, "name is not allowed")
	}
	return nil
}

func TestGormHookErrorKeepsStatus(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&GhItem{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	service, err := odata.NewService(db)
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	if err := service.RegisterEntity(&GhItem{}); err != nil {
		t.Fatalf("register: %v", err)
	}
	call := func(method, url, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, url, bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		service.ServeHTTP(w, req)
		return w
	}

	if w := call(http.MethodPost, "/GhItems", `{"ID":"a","Name":"ok"}`); w.Code != http.StatusCreated {
		t.Fatalf("POST ok: %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPost, "/GhItems", `{"ID":"b","Name":"bad"}`); w.Code != http.StatusBadRequest {
		t.Errorf("POST bad: want 400, got %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPatch, "/GhItems('a')", `{"Name":"bad"}`); w.Code != http.StatusBadRequest {
		t.Errorf("PATCH bad: want 400, got %d %s", w.Code, w.Body.String())
	}
	if w := call(http.MethodPatch, "/GhItems('a')", `{"Name":"fine"}`); w.Code >= 300 {
		t.Errorf("PATCH ok: %d %s", w.Code, w.Body.String())
	}
}
