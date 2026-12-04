-- Todas las cuentas ingresan con contraseña. Las que tienen la contraseña inicial
-- (nombre seguido de 123) deben cambiarla al ingresar.
ALTER TABLE users ADD COLUMN must_change_password INTEGER NOT NULL DEFAULT 0;
