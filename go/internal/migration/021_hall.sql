-- 按截止时间取前 50 条时，先从待接订单按序取候选，再查对应跑腿与楼栋。
CREATE INDEX open_orders_by_deadline ON orders(school,deadline,id DESC) WHERE state='open';
CREATE VIEW hall_errands AS
 SELECT o.school,o.id,o.version,o.payer_id AS owner_id,o.amount_fen,o.deadline,
 t.title,t.category,t.campus_code,t.origin,t.destination_code,t.pickup,t.destination
 FROM orders o JOIN LATERAL (
   SELECT e.title,e.category,b.campus_code,b.code AS origin,d.code AS destination_code,b.name AS pickup,d.name AS destination
   FROM errands e
   JOIN buildings b ON b.school=e.school AND b.code=e.pickup
   JOIN buildings d ON d.school=e.school AND d.code=e.destination
   WHERE e.school=o.school AND e.id=o.id LIMIT 1
 ) t ON true
 WHERE o.state='open' AND o.deadline>now();

CREATE VIEW hall_skills AS
 SELECT s.school,s.id,s.version,s.provider_id AS owner_id,s.price_fen AS amount_fen,t.starts_at AS deadline,s.title,'skill'::text AS category,
 b.campus_code,b.code AS origin,NULL::varchar AS destination_code,b.name AS pickup,s.tag AS destination
 FROM skills s JOIN buildings b ON s.school=b.school AND s.building=b.code
 JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 JOIN LATERAL (SELECT starts_at FROM skill_slots t WHERE t.school=s.school AND t.skill_id=s.id
 AND starts_at>now() ORDER BY starts_at LIMIT 1) t ON true
 WHERE s.active AND b.enabled AND c.enabled;
CREATE OR REPLACE VIEW hall_entries AS
 SELECT * FROM hall_errands UNION ALL SELECT * FROM hall_skills;
