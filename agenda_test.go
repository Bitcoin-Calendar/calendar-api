package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/gofiber/fiber/v2"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

//go:embed testdata/agenda-v1.sql
var fixtureAgendaSchema string

func expectAgenda(t *testing.T, app *fiber.App, address string, status int) []agendaEvent {
	t.Helper()
	response, err := app.Test(httptest.NewRequest(http.MethodGet, address, nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != status {
		t.Fatalf("%s returned %d, want %d", address, response.StatusCode, status)
	}
	if status != 200 || address[:7] != "/agenda" {
		return nil
	}
	var result struct{ Events []agendaEvent }
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result.Events
}

func TestAgendaPreservesLegacyReadsAndFiltersOnlyPublishedEvents(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { connection.Close() })
	old := DB_RU
	DB_RU = db
	t.Cleanup(func() { DB_RU = old })

	app := fiber.New()
	app.Get("/agenda", listAgendaHandler)
	app.Get("/agenda/:key", getAgendaHandler)
	expectAgenda(t, app, "/agenda?lang=ru&month=2027-01", 503)
	expectAgenda(t, app, "/agenda/missing?lang=ru", 503)
	if err := db.Exec(fixtureAgendaSchema).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`
		INSERT INTO agenda_cities VALUES ('city', 'Кёльн');
		INSERT INTO agenda_events(event_key,title,about,kind,format,date_precision,announced_year,announced_month,start_date,end_date,city_key,editorial_status,event_status,registration_status,entry,organizer_url)
		VALUES ('cross-year','Новый год','Описание','conference','hybrid','day',2026,NULL,'2026-12-31','2027-01-02','city','published','scheduled','open','free','https://example.org'),
		       ('undated','Анонс','Описание','conference','in_person','month',2027,'2027-02',NULL,NULL,'city','published','announced','unknown','unknown','https://example.org'),
		       ('private-month','Закрытый анонс','Описание','conference','in_person','month',2027,'2027-02',NULL,NULL,'city','draft','announced','unknown','free','https://example.org');
		INSERT INTO agenda_venues VALUES ('cross-year',0,'Событийный зал','https://example.org/venue');
		INSERT INTO agenda_participants(event_key,position,name) VALUES ('cross-year',0,'Александр');
		INSERT INTO agenda_schedule VALUES ('cross-year',0,'Подтвержденная программа');
	`).Error; err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		query string
		keys  []string
	}{
		{"month=2026-12", []string{"cross-year"}},
		{"month=2027-01&format=online", []string{"cross-year"}},
		{"month=2027-02", []string{"undated"}},
		{"month=2027-02&free=1", []string{}},
		{"month=2027-08&q=%D0%9A%D0%95%D0%9B%D0%AC%D0%9D", []string{"cross-year", "undated"}},
		{"month=2027-02&q=%D0%90%D0%9B%D0%95%D0%9A%D0%A1%D0%90%D0%9D%D0%94%D0%A0", []string{"cross-year"}},
		{"undated=1", []string{"undated"}},
	} {
		events := expectAgenda(t, app, "/agenda?lang=ru&"+test.query, 200)
		if events == nil {
			t.Fatalf("empty list for %s was null", test.query)
		}
		keys := make([]string, 0, len(events))
		for _, event := range events {
			keys = append(keys, event.EventKey)
		}
		if !reflect.DeepEqual(keys, test.keys) {
			t.Fatalf("%s returned %v, want %v", test.query, keys, test.keys)
		}
	}
	expectAgenda(t, app, "/agenda?lang=ru&month=2027-13", 400)
	expectAgenda(t, app, "/agenda/private-month?lang=ru", 404)
	expectAgenda(t, app, "/agenda/missing?lang=ru", 404)
	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/agenda/cross-year?lang=ru", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var detail struct {
		Data struct {
			agendaEvent
			Schedule []string `json:"schedule"`
		} `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || len(detail.Data.Participants) != 1 ||
		len(detail.Data.Venues) != 1 || len(detail.Data.Schedule) != 1 {
		t.Fatalf("unexpected detail: HTTP %d, %+v", response.StatusCode, detail.Data)
	}
}
