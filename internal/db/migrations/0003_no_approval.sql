-- Sin registro propio ya no hay cuentas por aprobar: las pendientes (importadas de la versión PHP)
-- se descartan si no tienen nada asociado y, si lo tienen, quedan aprobadas.
DELETE FROM users WHERE approval_status='pending'
  AND NOT EXISTS(SELECT 1 FROM orders WHERE user_id=users.id OR cancelled_by=users.id OR guest_reviewed_by=users.id OR guest_suggested_user_id=users.id)
  AND NOT EXISTS(SELECT 1 FROM rounds WHERE collector_id=users.id)
  AND NOT EXISTS(SELECT 1 FROM delivery_received WHERE received_by=users.id)
  AND NOT EXISTS(SELECT 1 FROM guest_link_reviews WHERE reviewed_by=users.id);
UPDATE users SET approval_status='approved' WHERE approval_status='pending';
