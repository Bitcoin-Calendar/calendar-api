CREATE TABLE agenda_schema (
    version INTEGER PRIMARY KEY CHECK (version = 1)
);
INSERT INTO agenda_schema VALUES (1);

CREATE TABLE agenda_cities (
    city_key TEXT PRIMARY KEY NOT NULL,
    label TEXT NOT NULL CHECK (length(trim(label)) > 0)
);

CREATE TABLE agenda_events (
    event_key TEXT PRIMARY KEY NOT NULL,
    title TEXT NOT NULL CHECK (length(trim(title)) > 0),
    about TEXT NOT NULL CHECK (length(trim(about)) > 0),
    kind TEXT NOT NULL CHECK (kind IN ('conference', 'meetup')),
    format TEXT NOT NULL CHECK (format IN ('in_person', 'online', 'hybrid')),
    date_precision TEXT NOT NULL CHECK (date_precision IN ('day', 'month', 'year')),
    announced_year INTEGER NOT NULL CHECK (announced_year BETWEEN 1900 AND 9999),
    announced_month TEXT,
    start_date TEXT,
    end_date TEXT,
    timezone TEXT,
    local_hours TEXT,
    date_note TEXT,
    city_key TEXT REFERENCES agenda_cities(city_key),
    online_platform TEXT,
    editorial_status TEXT NOT NULL CHECK (editorial_status IN ('draft', 'published')),
    event_status TEXT NOT NULL CHECK (event_status IN ('scheduled', 'announced', 'postponed', 'cancelled')),
    registration_status TEXT NOT NULL CHECK (registration_status IN
        ('unknown', 'not_open', 'open', 'application', 'waitlist', 'sold_out', 'closed')),
    entry TEXT NOT NULL CHECK (entry IN ('unknown', 'free', 'paid')),
    price_summary TEXT,
    participation_notes TEXT,
    people_heading TEXT,
    organizer_url TEXT NOT NULL,
    ticket_url TEXT,
    registration_url TEXT,
    program_url TEXT,
    cover_url TEXT,
    cover_source TEXT,
    cover_alt TEXT,
    CHECK (local_hours IS NULL OR (timezone IS NOT NULL AND start_date IS NOT NULL)),
    CHECK (event_status <> 'scheduled' OR date_precision = 'day'),
    CHECK (format <> 'online' OR city_key IS NULL),
    CHECK (
        (date_precision = 'day' AND start_date IS NOT NULL AND end_date IS NOT NULL
         AND announced_month IS NULL AND substr(start_date, 1, 4) = printf('%04d', announced_year)
         AND date(start_date, '+0 days') IS start_date AND date(end_date, '+0 days') IS end_date
         AND start_date <= end_date)
        OR
        (date_precision = 'month' AND start_date IS NULL AND end_date IS NULL AND announced_month IS NOT NULL
         AND substr(announced_month, 1, 4) = printf('%04d', announced_year)
         AND date(announced_month || '-01', '+0 days') IS (announced_month || '-01'))
        OR
        (date_precision = 'year' AND start_date IS NULL AND end_date IS NULL AND announced_month IS NULL)
    ),
    CHECK ((cover_url IS NULL AND cover_source IS NULL AND cover_alt IS NULL)
        OR (cover_url IS NOT NULL AND cover_source IS NOT NULL AND cover_alt IS NOT NULL))
);

CREATE INDEX agenda_by_dates ON agenda_events (editorial_status, start_date, end_date, event_key);
CREATE INDEX agenda_by_announced_month ON agenda_events (editorial_status, announced_month, event_key);

CREATE TABLE agenda_venues (
    event_key TEXT NOT NULL REFERENCES agenda_events(event_key) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    map_url TEXT,
    PRIMARY KEY (event_key, position)
);

CREATE TABLE agenda_participants (
    event_key TEXT NOT NULL REFERENCES agenda_events(event_key) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    role TEXT,
    profile_url TEXT,
    profile_source TEXT,
    PRIMARY KEY (event_key, position),
    UNIQUE (event_key, name)
);

CREATE TABLE agenda_ticket_tiers (
    event_key TEXT NOT NULL REFERENCES agenda_events(event_key) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    label TEXT NOT NULL CHECK (length(trim(label)) > 0),
    quoted_price TEXT NOT NULL CHECK (length(trim(quoted_price)) > 0),
    includes_text TEXT,
    PRIMARY KEY (event_key, position)
);

CREATE TABLE agenda_schedule (
    event_key TEXT NOT NULL REFERENCES agenda_events(event_key) ON DELETE CASCADE,
    position INTEGER NOT NULL CHECK (position >= 0),
    line TEXT NOT NULL CHECK (length(trim(line)) > 0),
    PRIMARY KEY (event_key, position)
);

CREATE TABLE agenda_sources (
    event_key TEXT NOT NULL REFERENCES agenda_events(event_key) ON DELETE CASCADE,
    url TEXT NOT NULL,
    checked_on TEXT NOT NULL CHECK (date(checked_on, '+0 days') IS checked_on),
    PRIMARY KEY (event_key, url)
);
