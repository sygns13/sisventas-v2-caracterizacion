-- 12-reportes T1: reemplaza en la copia legado-ref los datos personales del dump por valores sintéticos
-- (en el texto de un PDF no se puede normalizar por columna, R118). Se corre tras restaurar, antes del token.
-- Documentos: misma longitud que el original. Los nombres llevan el id con ceros: el orden alfabético es estable.
UPDATE clientes SET
  nombre = CONCAT('CLIENTE ', LPAD(id, 3, '0')),
  documento = RPAD(CONCAT('9', LPAD(id, 6, '0')), CHAR_LENGTH(documento), '0'),
  direccion = IF(COALESCE(direccion, '') = '', direccion, CONCAT('DIRECCION CLIENTE ', id)),
  telefono = IF(COALESCE(telefono, '') = '', telefono, LPAD(id, 9, '9')),
  correo1 = IF(COALESCE(correo1, '') = '', correo1, CONCAT('cliente', id, '@ejemplo.test')),
  correo2 = IF(COALESCE(correo2, '') = '', correo2, CONCAT('cliente', id, 'b@ejemplo.test'));
UPDATE proveedors SET
  nombre = CONCAT('PROVEEDOR ', LPAD(id, 3, '0')),
  documento = RPAD(CONCAT('8', LPAD(id, 6, '0')), CHAR_LENGTH(documento), '0'),
  direccion = IF(COALESCE(direccion, '') = '', direccion, CONCAT('DIRECCION PROVEEDOR ', id)),
  telefono = IF(COALESCE(telefono, '') = '', telefono, LPAD(id, 7, '8')),
  anexo = IF(COALESCE(anexo, '') = '', anexo, LPAD(id, 3, '1')),
  celular = IF(COALESCE(celular, '') = '', celular, LPAD(id, 9, '9')),
  responsable = IF(COALESCE(responsable, '') = '', responsable, CONCAT('RESPONSABLE ', id));
-- El usuario de prueba conserva su nombre: es el del login
UPDATE users SET name = CONCAT('usuario-', id) WHERE name <> '{{usuario_prueba}}';
UPDATE users SET email = CONCAT('usuario', id, '@ejemplo.test');
UPDATE datos_users SET nombres = CONCAT('NOMBRES ', user_id), apellido_paterno = 'PATERNO', apellido_materno = 'MATERNO',
  direccion = '', telefono = '', documento = LPAD(id, 8, '7'), email = CONCAT('usuario', user_id, '@ejemplo.test');
UPDATE empresas SET razonsocial = CONCAT('EMPRESA SINTETICA ', id), nombre_comercial = CONCAT('COMERCIAL SINTETICA ', id),
  ruc = CONCAT('2000000000', id), direccion = 'DIRECCION EMPRESA', telefono = '', email = CONCAT('empresa', id, '@ejemplo.test');
UPDATE configs SET valor = 'https://cpe.ejemplo.test' WHERE id = 'url_consulta_cpe';
UPDATE cabecera_comprobantes c INNER JOIN ventas v ON v.id = c.venta_id LEFT JOIN clientes cl ON cl.id = v.cliente_id SET
  c.empr_razonsocial = 'EMPRESA SINTETICA 1', c.empr_nombrecomercial = 'COMERCIAL SINTETICA 1',
  c.empr_nroruc = '20000000001', c.empr_direccion = 'DIRECCION EMPRESA',
  c.clie_nombre = COALESCE(cl.nombre, c.clie_nombre), c.clie_numero = COALESCE(cl.documento, c.clie_numero),
  c.clie_correo_cpe1 = '', c.clie_correo_cpe2 = '';
UPDATE cobro_ventas SET
  numero_tarjeta = IF(COALESCE(numero_tarjeta, '') = '', numero_tarjeta, '1111'),
  banco = IF(COALESCE(banco, '') = '', banco, 'BANCO'),
  numero_cuenta = IF(COALESCE(numero_cuenta, '') = '', numero_cuenta, '000-111'),
  numero_celular = IF(COALESCE(numero_celular, '') = '', numero_celular, '999999999'),
  numero_cheque = IF(COALESCE(numero_cheque, '') = '', numero_cheque, 'CHEQUE-1'),
  codigo_operacion = IF(COALESCE(codigo_operacion, '') = '', codigo_operacion, 'OP-1');
UPDATE pago_proveedors SET
  numero_tarjeta = IF(COALESCE(numero_tarjeta, '') = '', numero_tarjeta, '1111'),
  banco = IF(COALESCE(banco, '') = '', banco, 'BANCO'),
  numero_cuenta = IF(COALESCE(numero_cuenta, '') = '', numero_cuenta, '000-111'),
  numero_celular = IF(COALESCE(numero_celular, '') = '', numero_celular, '999999999'),
  numero_cheque = IF(COALESCE(numero_cheque, '') = '', numero_cheque, 'CHEQUE-1'),
  codigo_operacion = IF(COALESCE(codigo_operacion, '') = '', codigo_operacion, 'OP-1');
UPDATE ingreso_salida_cajas SET concepto = CONCAT('CONCEPTO ', id);
