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

// @odata.bind inside inline (deep insert) navigation objects must set the foreign keys of the nested entity.

type NbSkill struct {
	ID   string `json:"ID" gorm:"primaryKey" odata:"key"`
	Name string `json:"Name"`
}

type NbDetail struct {
	ID       string   `json:"ID" gorm:"primaryKey" odata:"key"`
	ItemID   string   `json:"ItemID"`
	SkillID  string   `json:"SkillID"`
	Skill    *NbSkill `json:"Skill,omitempty" gorm:"foreignKey:SkillID;references:ID"`
	Hitpoint string   `json:"Hitpoint"`
}

type NbItem struct {
	ID     string    `json:"ID" gorm:"primaryKey" odata:"key"`
	Name   string    `json:"Name"`
	Detail *NbDetail `json:"Detail,omitempty" gorm:"foreignKey:ItemID;references:ID"`
}

func setupNestedBind(t *testing.T) (*odata.Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&NbSkill{}, &NbDetail{}, &NbItem{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db.Create(&NbSkill{ID: "S1", Name: "Schwerter"})
	service, err := odata.NewService(db)
	if err != nil {
		t.Fatalf("service: %v", err)
	}
	for _, e := range []interface{}{&NbSkill{}, &NbDetail{}, &NbItem{}} {
		if err := service.RegisterEntity(e); err != nil {
			t.Fatalf("register: %v", err)
		}
	}
	return service, db
}

func postNb(service *odata.Service, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/NbItems", bytes.NewReader([]byte(body)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	service.ServeHTTP(w, req)
	return w
}

func TestNestedBindInDeepInsert(t *testing.T) {
	service, db := setupNestedBind(t)
	w := postNb(service, `{"ID":"I1","Name":"Schwert","Detail":{"ID":"D1","Hitpoint":"1W6+4","Skill@odata.bind":"NbSkills('S1')"}}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var d NbDetail
	if err := db.First(&d, "id = ?", "D1").Error; err != nil {
		t.Fatalf("detail not stored: %v", err)
	}
	if d.SkillID != "S1" || d.ItemID != "I1" || d.Hitpoint != "1W6+4" {
		t.Fatalf("detail = %+v", d)
	}
}

func TestNestedBindUnknownReferenceFails(t *testing.T) {
	service, _ := setupNestedBind(t)
	w := postNb(service, `{"ID":"I2","Detail":{"ID":"D2","Skill@odata.bind":"NbSkills('NOPE')"}}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
}

func TestDeepInsertWithoutBindUnchanged(t *testing.T) {
	service, db := setupNestedBind(t)
	w := postNb(service, `{"ID":"I3","Detail":{"ID":"D3","SkillID":"S1"}}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var d NbDetail
	db.First(&d, "id = ?", "D3")
	if d.SkillID != "S1" {
		t.Fatalf("detail = %+v", d)
	}
}
