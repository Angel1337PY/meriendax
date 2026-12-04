-- Suscripciones a avisos (Web Push) de cada dispositivo y ajustes internos del servidor.
CREATE TABLE push_subscriptions (
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  endpoint TEXT NOT NULL UNIQUE,
  p256dh TEXT NOT NULL,
  auth TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours'))
);
CREATE INDEX push_subscriptions_user ON push_subscriptions(user_id);
CREATE TABLE app_settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
