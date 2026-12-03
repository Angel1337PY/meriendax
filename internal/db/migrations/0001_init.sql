-- Esquema inicial: equivalente al esquema final de la versión PHP.
CREATE TABLE users (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  password_hash TEXT NOT NULL,
  is_admin INTEGER NOT NULL DEFAULT 0 CHECK(is_admin IN (0,1)),
  created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
  auth_token TEXT,
  registration_ip TEXT NOT NULL DEFAULT '',
  registration_computer TEXT NOT NULL DEFAULT '',
  registration_computer_source TEXT NOT NULL DEFAULT '',
  approval_status TEXT NOT NULL DEFAULT 'pending' CHECK(approval_status IN ('pending','approved'))
);
CREATE TABLE venues (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1))
);
CREATE TABLE products (
  id INTEGER PRIMARY KEY,
  venue_id INTEGER NOT NULL REFERENCES venues(id),
  name TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  unit_price INTEGER NOT NULL CHECK(unit_price BETWEEN 0 AND 1000000),
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1))
);
CREATE INDEX products_by_venue ON products(venue_id);
CREATE TABLE product_photos (
  product_id INTEGER PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
  mime_type TEXT NOT NULL CHECK(mime_type IN ('image/jpeg','image/png','image/webp')),
  image BLOB NOT NULL CHECK(length(image) BETWEEN 1 AND 3145728)
);
CREATE TABLE product_usage (product_id INTEGER PRIMARY KEY REFERENCES products(id));
CREATE TABLE rounds (
  id INTEGER PRIMARY KEY,
  collector_id INTEGER NOT NULL REFERENCES users(id),
  venue_id INTEGER NOT NULL REFERENCES venues(id),
  venue_name TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','closed','cancelled')),
  created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
  ended_at TEXT,
  observation TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX one_open_round ON rounds(status) WHERE status='open';
CREATE TABLE orders (
  id INTEGER PRIMARY KEY,
  round_id INTEGER NOT NULL REFERENCES rounds(id),
  user_id INTEGER REFERENCES users(id),
  notes TEXT NOT NULL DEFAULT '',
  paid_amount INTEGER NOT NULL DEFAULT 0 CHECK(paid_amount BETWEEN 0 AND 1000000000),
  payment_method TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
  status TEXT NOT NULL DEFAULT 'active' CHECK(status IN ('active','cancelled')),
  cancelled_at TEXT,
  cancelled_by INTEGER REFERENCES users(id),
  guest_name TEXT NOT NULL DEFAULT '',
  guest_token_hash TEXT,
  guest_ip TEXT NOT NULL DEFAULT '',
  guest_computer TEXT NOT NULL DEFAULT '',
  guest_computer_source TEXT NOT NULL DEFAULT '',
  guest_suggested_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
  guest_link_status TEXT NOT NULL DEFAULT 'registered' CHECK(guest_link_status IN ('registered','pending','approved')),
  guest_reviewed_by INTEGER REFERENCES users(id),
  guest_reviewed_at TEXT,
  guest_created_at TEXT,
  CHECK(user_id IS NOT NULL OR (guest_token_hash IS NOT NULL AND length(guest_name)>0))
);
CREATE INDEX orders_by_user ON orders(user_id);
CREATE UNIQUE INDEX one_active_order_per_person ON orders(round_id,user_id) WHERE status='active';
CREATE UNIQUE INDEX one_active_guest_order ON orders(round_id,guest_token_hash) WHERE status='active' AND guest_token_hash IS NOT NULL;
CREATE TRIGGER orders_updated AFTER UPDATE ON orders BEGIN
  UPDATE orders SET updated_at=datetime('now','-3 hours') WHERE id=NEW.id;
END;
CREATE TABLE order_items (
  id INTEGER PRIMARY KEY,
  order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  product_id INTEGER NOT NULL REFERENCES products(id),
  product_name TEXT NOT NULL,
  unit_price INTEGER NOT NULL CHECK(unit_price BETWEEN 0 AND 1000000),
  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 999),
  UNIQUE(order_id,product_id)
);
CREATE TRIGGER remember_product_usage AFTER INSERT ON order_items BEGIN
  INSERT OR IGNORE INTO product_usage(product_id) VALUES(NEW.product_id);
END;
CREATE TABLE delivery_received (
  round_id INTEGER NOT NULL REFERENCES rounds(id),
  product_id INTEGER NOT NULL REFERENCES products(id),
  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 0 AND 1000000),
  received_by INTEGER NOT NULL REFERENCES users(id),
  updated_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours')),
  PRIMARY KEY(round_id,product_id)
);
CREATE TABLE guest_link_reviews (
  id INTEGER PRIMARY KEY,
  order_id INTEGER NOT NULL REFERENCES orders(id) ON DELETE CASCADE,
  old_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
  new_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
  reviewed_by INTEGER NOT NULL REFERENCES users(id),
  created_at TEXT NOT NULL DEFAULT (datetime('now','-3 hours'))
);
CREATE TABLE guest_limits (bucket TEXT PRIMARY KEY, started_at INTEGER NOT NULL, hits INTEGER NOT NULL);
CREATE TABLE login_attempts (bucket TEXT PRIMARY KEY, failures INTEGER NOT NULL, last_attempt INTEGER NOT NULL, blocked_until INTEGER NOT NULL);
CREATE INDEX login_attempts_expiry ON login_attempts(last_attempt);
CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  data TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);

-- Catálogo inicial.
INSERT INTO venues(id,name,active) VALUES
(1,'Local del Excel (configurar)',1),
(2,'Coco Loli',1);
INSERT INTO products(id,venue_id,name,description,unit_price,active) VALUES
(1,1,'Empanada de jamón','EMPA JAMON en el Excel',5000,1),
(2,1,'Empanada de carne','EMPA CARNE en el Excel',5000,1),
(3,1,'Delivery','DERLIREVY en el Excel; importe editable',5000,1),
(4,2,'Açaí de Frutas - 170 ml','Açaí · Frutas · vaso de 170 ml',10000,1),
(5,2,'Açaí de Frutas - 300 ml','Açaí · Frutas · vaso de 300 ml',15000,1),
(6,2,'Açaí de Frutas - 400 ml','Açaí · Frutas · vaso de 400 ml',20000,1),
(7,2,'Açaí de Frutas - 500 ml','Açaí · Frutas · vaso de 500 ml',25000,1),
(8,2,'Açaí de Dos leches - 170 ml','Açaí · Dos leches · vaso de 170 ml',10000,1),
(9,2,'Açaí de Dos leches - 300 ml','Açaí · Dos leches · vaso de 300 ml',15000,1),
(10,2,'Açaí de Dos leches - 400 ml','Açaí · Dos leches · vaso de 400 ml',20000,1),
(11,2,'Açaí de Dos leches - 500 ml','Açaí · Dos leches · vaso de 500 ml',25000,1),
(12,2,'Açaí de Oreo - 170 ml','Açaí · Oreo · vaso de 170 ml',15000,1),
(13,2,'Açaí de Oreo - 300 ml','Açaí · Oreo · vaso de 300 ml',20000,1),
(14,2,'Açaí de Oreo - 400 ml','Açaí · Oreo · vaso de 400 ml',30000,1),
(15,2,'Açaí de Oreo - 500 ml','Açaí · Oreo · vaso de 500 ml',35000,1),
(16,2,'Açaí de Oreo y Nutella - 300 ml','Açaí · Oreo y Nutella · vaso de 300 ml',23000,1),
(17,2,'Açaí de Oreo y Nutella - 400 ml','Açaí · Oreo y Nutella · vaso de 400 ml',32000,1),
(18,2,'Açaí de Oreo y Nutella - 500 ml','Açaí · Oreo y Nutella · vaso de 500 ml',38000,1),
(19,2,'Açaí de Oreo con frutas - 300 ml','Açaí · Oreo con frutas · vaso de 300 ml',23000,1),
(20,2,'Açaí de Oreo con frutas - 400 ml','Açaí · Oreo con frutas · vaso de 400 ml',32000,1),
(21,2,'Açaí de Oreo con frutas - 500 ml','Açaí · Oreo con frutas · vaso de 500 ml',38000,1),
(22,2,'Açaí de Nutella con frutas - 300 ml','Açaí · Nutella con frutas · vaso de 300 ml',23000,1),
(23,2,'Açaí de Nutella con frutas - 400 ml','Açaí · Nutella con frutas · vaso de 400 ml',32000,1),
(24,2,'Açaí de Nutella con frutas - 500 ml','Açaí · Nutella con frutas · vaso de 500 ml',38000,1),
(25,2,'Açaí de Nutella - 170 ml','Açaí · Nutella · vaso de 170 ml',15000,1),
(26,2,'Açaí de Nutella - 300 ml','Açaí · Nutella · vaso de 300 ml',20000,1),
(27,2,'Açaí de Nutella - 400 ml','Açaí · Nutella · vaso de 400 ml',30000,1),
(28,2,'Açaí de Nutella - 500 ml','Açaí · Nutella · vaso de 500 ml',35000,1),
(29,2,'Pastafrola','Dulces · Precio por unidad del menú',3000,1),
(30,2,'Dona de chocolate','Dulces · Precio por unidad del menú',3000,1),
(31,2,'Dona de azúcar','Dulces · Precio por unidad del menú',3000,1),
(32,2,'Rollo de canela','Dulces · Precio por unidad del menú',3000,1),
(33,2,'Bollo de dulce de leche','Dulces · Precio por unidad del menú',3000,1),
(34,2,'Torta de chocolate','Dulces · Precio por unidad del menú',3000,1),
(35,2,'Torta de vainilla','Dulces · Precio por unidad del menú',3000,1),
(36,2,'Galletita de masmelo','Dulces · Precio por unidad del menú',2000,1),
(37,2,'Kukis con chispas de chocolate','Dulces · Precio por unidad del menú',5000,1),
(38,2,'Pavé de chocolate','Dulces · Precio por unidad del menú',5000,1),
(39,2,'Pavé de vainilla','Dulces · Precio por unidad del menú',5000,1),
(40,2,'Pavé mixto','Dulces · Precio por unidad del menú',5000,1),
(41,2,'Galletita de avena','Dulces · Precio por unidad del menú',4000,1),
(42,2,'Brownie','Dulces · Precio por unidad del menú',6000,1),
(43,2,'Torta gourmet de chocolate','Dulces · Precio por unidad del menú',10000,1),
(44,2,'Torta gourmet de vainilla','Dulces · Precio por unidad del menú',10000,1),
(45,2,'Torta gourmet mixta','Dulces · Precio por unidad del menú',10000,1),
(46,2,'Alfajor de chocolate','Dulces · Precio por unidad del menú',4000,1),
(47,2,'Arroz con leche','Dulces · Precio por unidad del menú',5000,1),
(48,2,'Sagú','Dulces · Precio por unidad del menú',5000,1),
(49,2,'Torta helada','Dulces · Precio por unidad del menú',10000,1),
(50,2,'Kukis con Nutella','Dulces · Precio por unidad del menú',4000,1),
(51,2,'Mini kuki','Dulces · Precio por unidad del menú',7000,1),
(52,2,'Helado soft - Cono G. 2.000','Helados soft · Cono · Tamaño no especificado en el menú',2000,1),
(53,2,'Helado soft - Cono G. 3.000','Helados soft · Cono · Tamaño no especificado en el menú',3000,1),
(54,2,'Helado soft - Cono G. 5.000','Helados soft · Cono · Tamaño no especificado en el menú',5000,1),
(55,2,'Helado soft con Oreo - G. 5.000','Helados soft · Con Oreo · Tamaño no especificado en el menú',5000,1),
(56,2,'Helado soft con Oreo - G. 10.000','Helados soft · Con Oreo · Tamaño no especificado en el menú',10000,1),
(57,2,'Helado soft - Isopor G. 5.000','Helados soft · Isopor · Tamaño no especificado en el menú',5000,1),
(58,2,'Helado soft - Isopor G. 8.000','Helados soft · Isopor · Tamaño no especificado en el menú',8000,1),
(59,2,'Helado soft - Isopor 1/2','Helados soft · Presentación Isopor 1/2 del menú',18000,1),
(60,2,'Helado soft - Isopor 1 kg','Helados soft · Isopor de 1 kg',35000,1),
(61,2,'Helado a granel - Isopor G. 5.000','Helados a granel · Isopor · Tamaño no especificado en el menú',5000,1),
(62,2,'Helado a granel - Isopor G. 8.000','Helados a granel · Isopor · Tamaño no especificado en el menú',8000,1),
(63,2,'Helado a granel - Isopor 1/2','Helados a granel · Presentación Isopor 1/2 del menú',20000,1),
(64,2,'Helado a granel - Isopor 1 kg','Helados a granel · Isopor de 1 kg',38000,1),
(65,2,'Batido de Chocolate - 300 ml','Batidos · Chocolate · 300 ml',10000,1),
(66,2,'Batido de Chocolate - 400 ml','Batidos · Chocolate · 400 ml',15000,1),
(67,2,'Batido de Chocolate - 500 ml','Batidos · Chocolate · 500 ml',20000,1),
(68,2,'Batido de Café - 300 ml','Batidos · Café · 300 ml',10000,1),
(69,2,'Batido de Café - 400 ml','Batidos · Café · 400 ml',15000,1),
(70,2,'Batido de Café - 500 ml','Batidos · Café · 500 ml',20000,1),
(71,2,'Batido de Oreo - 300 ml','Batidos · Oreo · 300 ml',10000,1),
(72,2,'Batido de Oreo - 400 ml','Batidos · Oreo · 400 ml',15000,1),
(73,2,'Batido de Oreo - 500 ml','Batidos · Oreo · 500 ml',20000,1),
(74,2,'Batido de Fresa - 300 ml','Batidos · Fresa · 300 ml',10000,1),
(75,2,'Batido de Fresa - 400 ml','Batidos · Fresa · 400 ml',15000,1),
(76,2,'Batido de Fresa - 500 ml','Batidos · Fresa · 500 ml',20000,1),
(77,2,'Batido de Vainilla - 300 ml','Batidos · Vainilla · 300 ml',10000,1),
(78,2,'Batido de Vainilla - 400 ml','Batidos · Vainilla · 400 ml',15000,1),
(79,2,'Batido de Vainilla - 500 ml','Batidos · Vainilla · 500 ml',20000,1),
(80,2,'Batido de Granizado - 300 ml','Batidos · Granizado · 300 ml',10000,1),
(81,2,'Batido de Granizado - 400 ml','Batidos · Granizado · 400 ml',15000,1),
(82,2,'Batido de Granizado - 500 ml','Batidos · Granizado · 500 ml',20000,1),
(83,2,'Batido de Banana - 300 ml','Batidos · Banana · 300 ml',10000,1),
(84,2,'Batido de Banana - 400 ml','Batidos · Banana · 400 ml',15000,1),
(85,2,'Batido de Banana - 500 ml','Batidos · Banana · 500 ml',20000,1),
(86,2,'Sundae de Frutilla - 300 ml','Sundae · Frutilla · 300 ml',12000,1),
(87,2,'Sundae de Ciruela - 300 ml','Sundae · Ciruela · 300 ml',12000,1),
(88,2,'Sundae de Frutas - 300 ml','Sundae · Frutas · 300 ml',12000,1),
(89,2,'Sundae de Banana - 300 ml','Sundae · Banana · 300 ml',12000,1),
(90,2,'Sundae de Brownie - 300 ml','Sundae · Brownie · 300 ml',15000,1),
(91,2,'Sundae de Nutella - 300 ml','Sundae · Nutella · 300 ml',15000,1),
(92,2,'Sundae de Brownie y Nutella - 300 ml','Sundae · Brownie y Nutella · 300 ml',20000,1);
