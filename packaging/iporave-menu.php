<?php
declare(strict_types=1);
// Fuente: PDF de 7 páginas compartido por el usuario, Google Drive 1HrazcTg9vYa5o50ntjC1EvE03_3yEt6Y.
$products = [];
$add = function (string $name,int $price,string $category,int $page,string $detail='') use (&$products): void {
    $products[] = ['name'=>$name,'unit_price'=>$price,'description'=>$category.($detail!=='' ? ' · '.$detail : ''),'source_page'=>$page];
};
foreach ([
    ['Empanada de pollo con catupiry',8000],['Empanada de pollo al horno',7000],
    ['Empanada JYQ al horno',7000],['Empanada JYQ frita',6000],['Empanada JYQ frita mediana',3000],
    ['Empanada de carne frita mediana',3000],['Empanada de carne frita',5000],['Empanada de carne al horno',6000],
    ['Empanada chilena',8000],['Empanada de picaña',8000],['Aros de cebolla',20000],
    ['Papas fritas tradicionales',23000],['Papas fritas rústicas',23000],['Pancitos chips',500],
] as [$name,$price]) $add($name,$price,'Entradas y para picar',1,str_contains($name,'JYQ')?'Jamón y queso':'');
foreach ([
    ['Súper pancho',12000],['Sándwich de milanesa de carne',12000],
    ['Sándwich de verdura integral',17000],['Sándwich de verdura blanco',16000],
    ['Sándwich JYQ integral',15000],['Sándwich JYQ blanco',14000],
    ['Mixto pan integral',15000],['Mixto integral chico',8000],['Mixto pan blanco',12000],['Mixto blanco chico',7000],
] as [$name,$price]) $add($name,$price,'Sándwiches y rápidos',1,str_contains($name,'JYQ')?'Jamón y queso':'');
foreach ([['Hamburguesa simple',28000],['Hamburguesa especial',32000],['Hamburguesa katupiry y bacon',38000]] as [$name,$price]) $add($name,$price,'Hamburguesas',1);
foreach ([['Súper pancho + Coca 250 ml',15000],['Hamburguesa simple + Coca 250 ml',31000],['Hamburguesa especial + Coca 500 ml',37000]] as [$name,$price]) $add($name,$price,'Combos',1);
foreach ([
    ['Milanesa de carne (plato)',20000],['Marinera de carne',20000],['Pollo frito mini',15000],
    ['Pollo frito mediano',25000],['Pollo frito grande',35000],['Arroz con queso',10000],['Huevo revuelto',15000],
] as [$name,$price]) $add($name,$price,'Platos principales',2);
foreach ([['Ensalada mixta',10000],['Ensalada César',30000],['Ensalada César con bacon',35000]] as [$name,$price]) $add($name,$price,'Ensaladas',2);
foreach (['roja','blanca'] as $sauce) {
    $add('Ñoquis - salsa '.$sauce,18000,'Pastas · Ñoquis',3);
    $add('Ñoquis con papa - salsa '.$sauce,18000,'Pastas · Ñoquis',3,'Presentación con papa indicada en el menú');
}
$add('Ñoquis a la boloñesa',20000,'Pastas · Ñoquis',3);
foreach (['Verdura','Pollo','Jamón y queso','Carne'] as $filling) foreach (['roja','blanca'] as $sauce) $add('Ravioles de '.$filling.' - salsa '.$sauce,23000,'Pastas · Ravioles',3);
$add('Ravioles a la boloñesa',25000,'Pastas · Ravioles',3,'Relleno no especificado en el menú');
foreach (['roja','blanca'] as $sauce) $add('Fetuchini - salsa '.$sauce,18000,'Pastas · Fetuchini',3);
$add('Fetuchini a la boloñesa',20000,'Pastas · Fetuchini',3);
foreach ([['Muzzarella',22000],['Pepperoni',25000]] as [$flavor,$price]) $add('Pizzeta de '.$flavor,$price,'Pizzetas',4);
foreach ([['Muzzarella',42000],['Pepperoni',45000],['Napolitana',45000],['Pollo katupiry',50000],['Choclo',42000],['Bacon y cheddar',55000]] as [$flavor,$price]) $add('Pizza de '.$flavor,$price,'Pizzas',4);
foreach ([['Chipa',5000],['Mbeju',8000],['Mbeju relleno',10000]] as [$name,$price]) $add($name,$price,'Tradicionales y desayuno',5);
foreach ([5000,10000] as $price) $add('Medialuna - G. '.number_format($price,0,',','.'),$price,'Panadería y dulces',5,'Varios rellenos; el menú no identifica la variedad de este precio');
foreach ([10000,15000] as $price) $add('Croissant - G. '.number_format($price,0,',','.'),$price,'Panadería y dulces',5,'Varios rellenos; el menú no identifica la variedad de este precio');
foreach ([['Roll de canela',10000],['Dona',6000],['Budín',10000],['Bollo',7000],['Pasta frola',10000]] as [$name,$price]) $add($name,$price,'Panadería y dulces',5);
foreach ([
    ['Torta tres leches',12000],['Tiramisú',12000],['Brownie',10000],['Pionono',12000],['Crema',10000],
    ['Arroz con leche',10000],['Alfajor de maicena',5000],['Alfajores bañados',10000],
] as [$name,$price]) $add($name,$price,'Dulces',6);
foreach ([2000,3000] as $price) $add('Alfajorcitos varios - G. '.number_format($price,0,',','.'),$price,'Dulces',6,'Variedad no especificada en el menú');
$add('Caja de alfajorcitos x 6',12000,'Dulces',6,'Caja de seis unidades');
foreach ([2000,3000] as $price) $add('Galletitas boutique - G. '.number_format($price,0,',','.'),$price,'Dulces',6,'Variedad no especificada en el menú');
$add('Galletita integral',1500,'Dulces',6);
$add('Ensalada de frutas',12000,'Dulces',6);
foreach ([['Espresso doble',12000],['Americano',12000],['Capuccino',16000]] as [$name,$price]) $add($name,$price,'Bebidas calientes',7);
foreach ([16000,18000] as $price) $add('Latte caliente - G. '.number_format($price,0,',','.'),$price,'Bebidas calientes',7,'Varios sabores; el menú no identifica el sabor de este precio');
$add('Mocca',18000,'Bebidas calientes',7);
$add('Cocido con leche',7000,'Bebidas calientes',7);
foreach ([['Americano frío',19000],['Latte frío',20000],['Mocca frío',20000],['Jugo natural de naranja',10000],['Jugo natural de piña',12000],['Jugo natural de durazno',12000]] as [$name,$price]) $add($name,$price,'Bebidas frías',7);
return $products;
