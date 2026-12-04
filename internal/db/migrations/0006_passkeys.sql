-- Llaves de acceso (huella, rostro o PIN del dispositivo) para ingresar sin contraseña.
CREATE TABLE passkeys (
  id INTEGER PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  credential_id BLOB NOT NULL UNIQUE,
  public_key BLOB NOT NULL,
  sign_count INTEGER NOT NULL DEFAULT 0,
  device TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
  last_used_at TEXT
);
CREATE INDEX passkeys_user ON passkeys(user_id);
