-- 002: life-planner upgrade: categories, richer tasks (priority/status/time/recurrence), habits,
--      notifications, finance, avatar.  Existing tasks and kinds are converted, nothing is lost.

ALTER TABLE users ADD COLUMN avatar TEXT;

CREATE TABLE categories (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL CHECK (length(name) BETWEEN 1 AND 40),
    icon        TEXT    NOT NULL DEFAULT '📌' CHECK (length(icon) BETWEEN 1 AND 8),
    color       TEXT    NOT NULL DEFAULT '#3b82f6' CHECK (color GLOB '#[0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]'),
    description TEXT    NOT NULL DEFAULT '' CHECK (length(description) <= 200),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX uq_categories_user_name ON categories(user_id, name COLLATE NOCASE);
CREATE INDEX idx_categories_user ON categories(user_id, sort_order);

-- The eight default categories for every existing user (new users get them on first visit).
INSERT INTO categories (user_id, name, icon, color, description, sort_order)
SELECT u.id, d.name, d.icon, d.color, d.descr, d.ord
FROM users u CROSS JOIN (
    SELECT 'شخصی' AS name, '🧑' AS icon, '#22d3ee' AS color, 'فعالیت‌های شخصی' AS descr, 1 AS ord
    UNION ALL SELECT 'تحصیل و آموزش', '🎓', '#6366f1', 'درس، دوره و یادگیری', 2
    UNION ALL SELECT 'شغل و کسب‌وکار', '💼', '#3b82f6', 'کار، پروژه و جلسه', 3
    UNION ALL SELECT 'سلامت و ورزش', '💪', '#34d399', 'ورزش، تغذیه و سلامت', 4
    UNION ALL SELECT 'روابط اجتماعی', '🤝', '#a78bfa', 'خانواده، دوستان و مناسبت‌ها', 5
    UNION ALL SELECT 'خانه و مسئولیت‌ها', '🏠', '#0ea5e9', 'کارهای خانه و مسئولیت‌ها', 6
    UNION ALL SELECT 'امور مالی و اداری', '🧾', '#f59e0b', 'پرداخت‌ها و کارهای اداری', 7
    UNION ALL SELECT 'تفریح و سرگرمی', '🎮', '#ec4899', 'استراحت و سرگرمی', 8
) d;
INSERT INTO user_settings (user_id, key, value) SELECT id, 'cat_seeded', '1' FROM users WHERE true
    ON CONFLICT(user_id, key) DO NOTHING;

-- Tasks are rebuilt (SQLite cannot relax the old CHECKs with ALTER). Old kinds map onto the new categories.
CREATE TABLE tasks_new (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id   INTEGER REFERENCES projects(id) ON DELETE CASCADE,
    category_id  INTEGER REFERENCES categories(id) ON DELETE SET NULL,
    title        TEXT    NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
    description  TEXT    NOT NULL DEFAULT '' CHECK (length(description) <= 2000),
    priority     INTEGER NOT NULL DEFAULT 3 CHECK (priority BETWEEN 1 AND 4),
    status       TEXT    NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'completed', 'cancelled')),
    start_date   TEXT    CHECK (start_date IS NULL OR start_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    due_date     TEXT    CHECK (due_date IS NULL OR due_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    start_time   TEXT    CHECK (start_time IS NULL OR start_time GLOB '[0-2][0-9]:[0-5][0-9]'),
    duration_min INTEGER CHECK (duration_min IS NULL OR duration_min BETWEEN 1 AND 1440),
    progress     INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    remind_before INTEGER CHECK (remind_before IS NULL OR remind_before BETWEEN 0 AND 43200),
    repeat_type  TEXT    NOT NULL DEFAULT 'none' CHECK (repeat_type IN ('none', 'daily', 'weekly', 'monthly', 'yearly', 'weekdays', 'interval')),
    repeat_every INTEGER NOT NULL DEFAULT 1 CHECK (repeat_every BETWEEN 1 AND 365),
    repeat_days  TEXT    NOT NULL DEFAULT '',
    repeat_until TEXT    CHECK (repeat_until IS NULL OR repeat_until GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    series_id    INTEGER,
    completed_at TEXT,
    created_at   TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO tasks_new (id, user_id, project_id, category_id, title, priority, status, due_date, progress, completed_at, created_at, updated_at)
SELECT t.id, t.user_id, t.project_id,
       (SELECT c.id FROM categories c WHERE c.user_id = t.user_id AND c.name =
            CASE t.kind WHEN 'work' THEN 'شغل و کسب‌وکار' WHEN 'family' THEN 'خانه و مسئولیت‌ها' ELSE 'شخصی' END),
       t.title, 3,
       CASE t.done WHEN 1 THEN 'completed' ELSE 'todo' END,
       t.due_date, t.done * 100,
       CASE t.done WHEN 1 THEN t.created_at END,
       t.created_at, t.created_at
FROM tasks t WHERE t.user_id IS NOT NULL;

DROP TABLE tasks;
ALTER TABLE tasks_new RENAME TO tasks;

CREATE INDEX idx_tasks_user_due ON tasks(user_id, due_date);
CREATE INDEX idx_tasks_user_status ON tasks(user_id, status, due_date);
CREATE INDEX idx_tasks_category ON tasks(category_id);
CREATE INDEX idx_tasks_project ON tasks(project_id);
-- A recurring series can never get two occurrences on the same day (no duplicate records).
CREATE UNIQUE INDEX uq_tasks_series_due ON tasks(series_id, due_date) WHERE series_id IS NOT NULL;

-- Habits ------------------------------------------------------------------------------------------
CREATE TABLE habits (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    icon        TEXT    NOT NULL DEFAULT '✅' CHECK (length(icon) BETWEEN 1 AND 8),
    color       TEXT    NOT NULL DEFAULT '#22d3ee',
    days        TEXT    NOT NULL DEFAULT '0,1,2,3,4,5,6',          -- scheduled weekdays, 0 = Saturday
    goal_type   TEXT    NOT NULL DEFAULT 'daily' CHECK (goal_type IN ('daily', 'weekly')),
    goal_count  INTEGER NOT NULL DEFAULT 1 CHECK (goal_count BETWEEN 1 AND 7),   -- times per week (weekly goal)
    remind_time TEXT    CHECK (remind_time IS NULL OR remind_time GLOB '[0-2][0-9]:[0-5][0-9]'),
    created_at  TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_habits_user ON habits(user_id);

CREATE TABLE habit_logs (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    habit_id INTEGER NOT NULL REFERENCES habits(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    log_date TEXT    NOT NULL CHECK (log_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    UNIQUE (habit_id, log_date)
);
CREATE INDEX idx_habit_logs_user_date ON habit_logs(user_id, log_date);

-- In-app notifications (ref makes every reminder fire exactly once) ------------------------------------
CREATE TABLE notifications (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK (kind IN ('task', 'overdue', 'habit', 'info')),
    title      TEXT    NOT NULL,
    body       TEXT    NOT NULL DEFAULT '',
    link       TEXT    NOT NULL DEFAULT '',
    ref        TEXT    NOT NULL,
    read_at    TEXT,
    created_at TEXT    NOT NULL,
    UNIQUE (user_id, ref)
);
CREATE INDEX idx_notifications_user ON notifications(user_id, read_at, id);

-- Finance -------------------------------------------------------------------------------------------
CREATE TABLE fin_categories (
    id      INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name    TEXT    NOT NULL CHECK (length(name) BETWEEN 1 AND 40),
    type    TEXT    NOT NULL CHECK (type IN ('income', 'expense')),
    color   TEXT    NOT NULL DEFAULT '#3b82f6',
    UNIQUE (user_id, type, name)
);

CREATE TABLE transactions (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type        TEXT    NOT NULL CHECK (type IN ('income', 'expense')),
    category_id INTEGER REFERENCES fin_categories(id) ON DELETE SET NULL,
    amount      INTEGER NOT NULL CHECK (amount > 0 AND amount <= 1000000000000),
    note        TEXT    NOT NULL DEFAULT '' CHECK (length(note) <= 200),
    tx_date     TEXT    NOT NULL CHECK (tx_date GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
    created_at  TEXT    NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_tx_user_date ON transactions(user_id, tx_date);

CREATE TABLE budgets (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category_id INTEGER NOT NULL REFERENCES fin_categories(id) ON DELETE CASCADE,
    month       TEXT    NOT NULL CHECK (month GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]'),   -- Jalali year-month
    amount      INTEGER NOT NULL CHECK (amount > 0 AND amount <= 1000000000000),
    UNIQUE (user_id, category_id, month)
);
