-- name: CreatePlan :one
INSERT INTO frotacerta_v2.maintenance_plans (id,vehicle_id,name,interval_km,interval_days,baseline_km,baseline_on,active)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;

-- name: UpdatePlan :one
UPDATE frotacerta_v2.maintenance_plans
SET name=$3,interval_km=$4,interval_days=$5,baseline_km=$6,baseline_on=$7,active=$8
WHERE id=$1 AND vehicle_id=$2 RETURNING *;

-- name: ListPlans :many
SELECT * FROM frotacerta_v2.maintenance_plans WHERE vehicle_id=$1 ORDER BY name,id;

-- name: LockPlan :one
SELECT * FROM frotacerta_v2.maintenance_plans WHERE id=$1 AND vehicle_id=$2 FOR UPDATE;

-- name: ListActivePlans :many
SELECT id, vehicle_id FROM frotacerta_v2.maintenance_plans
WHERE active AND id > sqlc.arg(after_id)::uuid ORDER BY id LIMIT 200;

-- name: ResetPlanBaseline :exec
UPDATE frotacerta_v2.maintenance_plans SET baseline_km=$2,baseline_on=$3 WHERE id=$1;

-- name: OpenOrder :one
INSERT INTO frotacerta_v2.maintenance_orders (id,vehicle_id,plan_id,description,status,due_reason)
VALUES ($1,$2,$3,$4,'OPEN',$5) RETURNING *;

-- name: HasOpenOrder :one
SELECT EXISTS (SELECT 1 FROM frotacerta_v2.maintenance_orders WHERE plan_id=$1 AND status='OPEN');

-- name: GetOrder :one
SELECT * FROM frotacerta_v2.maintenance_orders WHERE id=$1 AND vehicle_id=$2;

-- name: LockOrder :one
SELECT * FROM frotacerta_v2.maintenance_orders WHERE id=$1 AND vehicle_id=$2 FOR UPDATE;

-- name: ListOrders :many
SELECT o.*, COALESCE((SELECT sum(i.quantity * i.unit_cost_cents)
 FROM frotacerta_v2.maintenance_order_items i WHERE i.order_id=o.id), 0)::bigint AS total_cost_cents
FROM frotacerta_v2.maintenance_orders o WHERE o.vehicle_id=$1
ORDER BY o.opened_at DESC,o.id DESC LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CloseOrder :one
UPDATE frotacerta_v2.maintenance_orders SET status='CLOSED',closed_km=$3,closed_at=clock_timestamp()
WHERE id=$1 AND vehicle_id=$2 RETURNING *;

-- name: ListOrderItems :many
SELECT * FROM frotacerta_v2.maintenance_order_items WHERE order_id=$1 ORDER BY created_at,id;

-- name: AddOrderItem :one
INSERT INTO frotacerta_v2.maintenance_order_items (id,order_id,kind,description,quantity,unit_cost_cents)
VALUES ($1,$2,$3,$4,$5,$6) RETURNING *;

-- name: CountOrderItems :one
SELECT count(*) FROM frotacerta_v2.maintenance_order_items WHERE order_id=$1;

-- name: LockOdometer :exec
SELECT pg_advisory_xact_lock(7718, hashtext(sqlc.arg(scoped_vehicle)::uuid::text));

-- name: GetOdometer :one
SELECT km FROM frotacerta_v2.maintenance_odometer WHERE vehicle_id=$1;

-- name: SetOdometer :exec
INSERT INTO frotacerta_v2.maintenance_odometer (vehicle_id,km) VALUES ($1,$2)
ON CONFLICT (vehicle_id) DO UPDATE SET km=EXCLUDED.km;

-- name: AddMaintenanceAudit :exec
INSERT INTO frotacerta_v2.maintenance_audit (id,vehicle_id,actor_id,entity_id,action,changes)
VALUES ($1,$2,$3,$4,$5,$6);
