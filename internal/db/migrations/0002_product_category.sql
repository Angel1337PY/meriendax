-- Categoría de los artículos: agrupa el selector de la merienda.
ALTER TABLE products ADD COLUMN category TEXT NOT NULL DEFAULT '';
-- Los artículos importados traen la categoría al principio de la descripción ("Açaí · Frutas · vaso de 300 ml").
UPDATE products SET category=trim(substr(description,1,instr(description,' · ')-1)) WHERE instr(description,' · ')>1;
