-- SQLite: inicializado automaticamente por la aplicacion.
CREATE TABLE users (
 id INTEGER PRIMARY KEY, name TEXT NOT NULL COLLATE NOCASE UNIQUE,
 password_hash TEXT NOT NULL, is_admin INTEGER NOT NULL DEFAULT 0 CHECK(is_admin IN(0,1)),
 created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours'))
);
CREATE TABLE venues (
 id INTEGER PRIMARY KEY, name TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 1 CHECK(active IN(0,1))
);
CREATE TABLE products (
 id INTEGER PRIMARY KEY, venue_id INTEGER NOT NULL REFERENCES venues(id), name TEXT NOT NULL,
 description TEXT NOT NULL DEFAULT '', unit_price INTEGER NOT NULL CHECK(unit_price BETWEEN 0 AND 1000000),
 active INTEGER NOT NULL DEFAULT 1 CHECK(active IN(0,1))
);
CREATE TABLE rounds (
 id INTEGER PRIMARY KEY, collector_id INTEGER NOT NULL REFERENCES users(id),
 venue_id INTEGER NOT NULL REFERENCES venues(id), venue_name TEXT NOT NULL,
 status TEXT NOT NULL DEFAULT 'open' CHECK(status IN('open','closed','cancelled')),
 created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')), ended_at TEXT
);
CREATE UNIQUE INDEX one_open_round ON rounds(status) WHERE status='open';
CREATE TABLE orders (
 id INTEGER PRIMARY KEY, round_id INTEGER NOT NULL REFERENCES rounds(id), user_id INTEGER NOT NULL REFERENCES users(id),
 notes TEXT NOT NULL DEFAULT '', paid_amount INTEGER NOT NULL DEFAULT 0 CHECK(paid_amount BETWEEN 0 AND 1000000000),
 payment_method TEXT NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
 UNIQUE(round_id,user_id)
);
CREATE TABLE order_items (
 id INTEGER PRIMARY KEY, order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
 product_id INTEGER NOT NULL REFERENCES products(id), product_name TEXT NOT NULL,
 unit_price INTEGER NOT NULL CHECK(unit_price BETWEEN 0 AND 1000000),
 quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 999), UNIQUE(order_id,product_id)
);
CREATE INDEX orders_by_user ON orders(user_id);
CREATE INDEX products_by_venue ON products(venue_id);
CREATE TABLE product_photos (
 product_id INTEGER PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
 mime_type TEXT NOT NULL CHECK(mime_type IN ('image/jpeg','image/png','image/webp')),
 image BLOB NOT NULL CHECK(length(image) BETWEEN 1 AND 3145728)
);
CREATE TRIGGER orders_updated AFTER UPDATE ON orders
BEGIN
 UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=NEW.id;
END;
INSERT INTO venues(name) VALUES ('Local del Excel (configurar)');
INSERT INTO products(venue_id,name,description,unit_price) VALUES
 (1,'Empanada de jamón','EMPA JAMON en el Excel',5000),
 (1,'Empanada de carne','EMPA CARNE en el Excel',5000),
 (1,'Delivery','DERLIREVY en el Excel; importe editable',5000);
