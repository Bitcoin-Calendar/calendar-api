package main

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

type agendaVenue struct {
	EventKey string  `json:"-"`
	Name     string  `json:"name"`
	MapURL   *string `json:"map_url"`
}

type agendaParticipant struct {
	EventKey   string  `json:"-"`
	Name       string  `json:"name"`
	Role       *string `json:"role"`
	ProfileURL *string `json:"profile_url"`
}

type agendaTicket struct {
	Label        string  `json:"label"`
	QuotedPrice  string  `json:"quoted_price"`
	IncludesText *string `json:"includes_text"`
}

type agendaEvent struct {
	EventKey           string              `json:"event_key"`
	Title              string              `json:"title"`
	About              string              `json:"about"`
	Kind               string              `json:"kind"`
	Format             string              `json:"format"`
	DatePrecision      string              `json:"date_precision"`
	AnnouncedYear      int                 `json:"announced_year"`
	AnnouncedMonth     *string             `json:"announced_month"`
	StartDate          *string             `json:"start_date"`
	EndDate            *string             `json:"end_date"`
	Timezone           *string             `json:"timezone"`
	LocalHours         *string             `json:"local_hours"`
	DateNote           *string             `json:"date_note"`
	City               *string             `json:"city"`
	OnlinePlatform     *string             `json:"online_platform"`
	EventStatus        string              `json:"event_status"`
	RegistrationStatus string              `json:"registration_status"`
	Entry              string              `json:"entry"`
	PriceSummary       *string             `json:"price_summary"`
	ParticipationNotes *string             `json:"participation_notes"`
	PeopleHeading      *string             `json:"people_heading"`
	OrganizerURL       string              `json:"organizer_url"`
	TicketURL          *string             `json:"ticket_url"`
	RegistrationURL    *string             `json:"registration_url"`
	ProgramURL         *string             `json:"program_url"`
	CoverURL           *string             `json:"cover_url"`
	CoverSource        *string             `json:"cover_source"`
	CoverAlt           *string             `json:"cover_alt"`
	Venues             []agendaVenue       `json:"venues" gorm:"-"`
	Participants       []agendaParticipant `json:"participants" gorm:"-"`
}

var agendaKey = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
var agendaSearchFold = strings.NewReplacer("ё", "е", "-", " ", "–", " ", "—", " ", "‑", " ")

func requireAgenda(c *fiber.Ctx, db *gorm.DB) (bool, error) {
	var count int
	if err := db.Raw(`SELECT count(*) FROM sqlite_schema WHERE type='table'
		AND name IN ('agenda_schema', 'agenda_events', 'agenda_cities', 'agenda_venues',
			'agenda_participants', 'agenda_ticket_tiers', 'agenda_schedule')`).Scan(&count).Error; err != nil {
		return false, queryFailed(c, err, "Failed to inspect agenda")
	}
	var versions []int
	if count == 7 {
		if err := db.Raw("SELECT version FROM agenda_schema").Scan(&versions).Error; err != nil {
			return false, queryFailed(c, err, "Failed to inspect agenda version")
		}
		if len(versions) == 1 && versions[0] == 1 {
			return true, nil
		}
	}
	return false, c.Status(503).JSON(fiber.Map{"error": "Agenda unavailable for this artifact"})
}

func publishedAgenda(db *gorm.DB) *gorm.DB {
	return db.Table("agenda_events AS e").
		Select("e.*, c.label AS city").
		Joins("LEFT JOIN agenda_cities AS c ON c.city_key = e.city_key").
		Where("e.editorial_status = 'published'")
}

func populateAgendaPeopleAndVenues(db *gorm.DB, events []agendaEvent) error {
	if len(events) == 0 {
		return nil
	}
	keys := make([]string, 0, len(events))
	byKey := make(map[string]*agendaEvent, len(events))
	for i := range events {
		e := &events[i]
		e.Venues, e.Participants = []agendaVenue{}, []agendaParticipant{}
		keys = append(keys, e.EventKey)
		byKey[e.EventKey] = e
	}
	var venues []agendaVenue
	if err := db.Raw("SELECT event_key,name,map_url FROM agenda_venues WHERE event_key IN ? ORDER BY position", keys).Scan(&venues).Error; err != nil {
		return err
	}
	for _, venue := range venues {
		e := byKey[venue.EventKey]
		e.Venues = append(e.Venues, venue)
	}
	var participants []agendaParticipant
	if err := db.Raw("SELECT event_key,name,role,profile_url FROM agenda_participants WHERE event_key IN ? ORDER BY position", keys).Scan(&participants).Error; err != nil {
		return err
	}
	for _, person := range participants {
		e := byKey[person.EventKey]
		e.Participants = append(e.Participants, person)
	}
	return nil
}

func foldAgenda(text string) string {
	return agendaSearchFold.Replace(strings.ToLower(text))
}

func agendaMatches(event agendaEvent, words []string) bool {
	fields := []string{event.Title}
	if event.City != nil {
		fields = append(fields, *event.City)
	}
	for _, venue := range event.Venues {
		fields = append(fields, venue.Name)
	}
	for _, person := range event.Participants {
		fields = append(fields, person.Name)
	}
	text := foldAgenda(strings.Join(fields, " "))
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func listAgendaHandler(c *fiber.Ctx) error {
	month := c.Query("month")
	var first time.Time
	if month != "" {
		var err error
		first, err = time.Parse("2006-01", month)
		if err != nil || first.Year() < 1900 || first.Format("2006-01") != month {
			return badParam(c, "month", month, "YYYY-MM")
		}
	}
	kind, format := c.Query("type"), c.Query("format")
	free, undated, search := c.Query("free"), c.Query("undated"), strings.TrimSpace(c.Query("q"))
	if kind != "" && kind != "conference" && kind != "meetup" {
		return badParam(c, "type", kind, "conference or meetup")
	}
	if format != "" && format != "in_person" && format != "online" {
		return badParam(c, "format", format, "in_person or online")
	}
	if free != "" && free != "1" {
		return badParam(c, "free", free, "1")
	}
	if undated != "" && undated != "1" {
		return badParam(c, "undated", undated, "1")
	}
	if len(search) > 512 || !utf8.ValidString(search) {
		return c.Status(400).JSON(fiber.Map{"error": "Invalid agenda search"})
	}

	db := dbFor(c)
	if ok, err := requireAgenda(c, db); !ok {
		return err
	}
	query := publishedAgenda(db)
	switch {
	case undated == "1":
		query = query.Where("e.start_date IS NULL")
	case search == "" && month != "":
		query = query.Where(`(e.start_date < ? AND e.end_date >= ?) OR e.announced_month = ?`,
			first.AddDate(0, 1, 0).Format("2006-01-02"), first.Format("2006-01-02"), month)
	}
	if kind != "" {
		query = query.Where("e.kind = ?", kind)
	}
	if format != "" {
		query = query.Where("e.format IN (?, 'hybrid')", format)
	}
	if free == "1" {
		query = query.Where("e.entry = 'free'")
	}
	events := []agendaEvent{}
	if err := query.Order(agendaOrder).
		Scan(&events).Error; err != nil {
		return queryFailed(c, err, "Failed to read agenda")
	}
	if err := populateAgendaPeopleAndVenues(db, events); err != nil {
		return queryFailed(c, err, "Failed to read agenda participants and venues")
	}
	if words := strings.Fields(foldAgenda(search)); len(words) != 0 {
		matches := events[:0]
		for _, event := range events {
			if agendaMatches(event, words) {
				matches = append(matches, event)
			}
		}
		events = matches
	}
	return c.JSON(fiber.Map{"events": events})
}

const agendaOrder = "coalesce(e.start_date, e.announced_month || '-99', printf('%04d-99-99', e.announced_year)), e.event_key"

func getAgendaHandler(c *fiber.Ctx) error {
	key := c.Params("key")
	if len(key) > 180 || !agendaKey.MatchString(key) {
		return c.Status(404).JSON(fiber.Map{"error": "Agenda event not found"})
	}
	db := dbFor(c)
	if ok, err := requireAgenda(c, db); !ok {
		return err
	}
	events := []agendaEvent{}
	if err := publishedAgenda(db).Where("e.event_key = ?", key).Scan(&events).Error; err != nil {
		return queryFailed(c, err, "Failed to read agenda event")
	}
	if len(events) == 0 {
		return c.Status(404).JSON(fiber.Map{"error": "Agenda event not found"})
	}
	if err := populateAgendaPeopleAndVenues(db, events); err != nil {
		return queryFailed(c, err, "Failed to read agenda event participants and venues")
	}
	tickets := []agendaTicket{}
	if err := db.Raw("SELECT label,quoted_price,includes_text FROM agenda_ticket_tiers WHERE event_key = ? ORDER BY position", key).Scan(&tickets).Error; err != nil {
		return queryFailed(c, err, "Failed to read agenda tickets")
	}
	schedule := []string{}
	if err := db.Raw("SELECT line FROM agenda_schedule WHERE event_key = ? ORDER BY position", key).Scan(&schedule).Error; err != nil {
		return queryFailed(c, err, "Failed to read agenda schedule")
	}
	return c.JSON(fiber.Map{"data": struct {
		agendaEvent
		Tickets  []agendaTicket `json:"tickets"`
		Schedule []string       `json:"schedule"`
	}{events[0], tickets, schedule}})
}
