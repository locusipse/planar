CREATE TABLE IF NOT EXISTS settings (
    "key" TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS claims (
    item INTEGER PRIMARY KEY REFERENCES work_items (id),
    generation INTEGER NOT NULL,
    holder TEXT,
    expires TEXT
);

CREATE TABLE IF NOT EXISTS edges (
    item INTEGER NOT NULL REFERENCES work_items (id),
    home TEXT NOT NULL,
    target INTEGER NOT NULL CHECK (target > 0),
    PRIMARY KEY (item, home, target)
);

CREATE TABLE IF NOT EXISTS parents (
    item INTEGER PRIMARY KEY REFERENCES work_items (id),
    home TEXT NOT NULL,
    target INTEGER NOT NULL CHECK (target > 0)
);

CREATE TABLE IF NOT EXISTS departures (
    item INTEGER PRIMARY KEY REFERENCES work_items (id),
    destination TEXT NOT NULL,
    packet TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS arrivals (
    receipt TEXT PRIMARY KEY,
    item INTEGER NOT NULL REFERENCES work_items (id),
    digest TEXT NOT NULL
);
