package odata_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	odata "github.com/nlstn/go-odata"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Entities with string keys: @odata.bind and navigation paths must accept the standard
// OData literal form ('abc') as well as the bare form.

type StrKeyTag struct {
	ID    string       `json:"ID" gorm:"primaryKey" odata:"key"`
	Label string       `json:"Label"`
	Notes []StrKeyNote `json:"Notes,omitempty" gorm:"foreignKey:TagID"`
}

type StrKeyNote struct {
	ID    string `json:"ID" gorm:"primaryKey" odata:"key"`
	TagID string `json:"TagID"`
	Text  string `json:"Text"`
}

type StrKeyThing struct {
	ID    string     `json:"ID" gorm:"primaryKey" odata:"key"`
	Name  string     `json:"Name"`
	TagID *string    `json:"TagID,omitempty"`
	Tag   *StrKeyTag `json:"Tag,omitempty" gorm:"foreignKey:TagID;references:ID"`
}

func setupStringKeyService(t *testing.T) (*odata.Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&StrKeyTag{}, &StrKeyNote{}, &StrKeyThing{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db.Create(&[]StrKeyTag{{ID: "TAG_A", Label: "A"}, {ID: "it's", Label: "Quote"}})
	db.Create(&StrKeyNote{ID: "N1", TagID: "TAG_A", Text: "first"})

	service, err := odata.NewService(db)
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	for _, e := range []interface{}{&StrKeyTag{}, &StrKeyNote{}, &StrKeyThing{}} {
		if err := service.RegisterEntity(e); err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	return service, db
}

func TestBindSingleNavigationWithQuotedStringKey(t *testing.T) {
	cases := map[string]string{
		"quoted":        "StrKeyTags('TAG_A')",
		"bare":          "StrKeyTags(TAG_A)",
		"escaped quote": "StrKeyTags('it''s')",
	}
	wantTag := map[string]string{"quoted": "TAG_A", "bare": "TAG_A", "escaped quote": "it's"}
	for name, ref := range cases {
		t.Run(name, func(t *testing.T) {
			service, db := setupStringKeyService(t)
			body, _ := json.Marshal(map[string]interface{}{"ID": "T1", "Name": "thing", "Tag@odata.bind": ref})
			req := httptest.NewRequest(http.MethodPost, "/StrKeyThings", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			service.ServeHTTP(w, req)
			if w.Code != http.StatusCreated {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			var thing StrKeyThing
			db.First(&thing, "id = ?", "T1")
			if thing.TagID == nil || *thing.TagID != wantTag[name] {
				t.Fatalf("TagID = %v, want %q", thing.TagID, wantTag[name])
			}
		})
	}
}

func TestBindUnknownStringKeyStillFails(t *testing.T) {
	service, _ := setupStringKeyService(t)
	body, _ := json.Marshal(map[string]interface{}{"ID": "T1", "Name": "thing", "Tag@odata.bind": "StrKeyTags('NOPE')"})
	req := httptest.NewRequest(http.MethodPost, "/StrKeyThings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	service.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", w.Code, w.Body.String())
	}
}

func TestNavigationCollectionItemWithQuotedStringKey(t *testing.T) {
	service, _ := setupStringKeyService(t)
	req := httptest.NewRequest(http.MethodGet, "/StrKeyTags('TAG_A')/Notes('N1')", nil)
	w := httptest.NewRecorder()
	service.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
}
