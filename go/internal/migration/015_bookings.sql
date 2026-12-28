CREATE TABLE bookings (
 school varchar(32) NOT NULL,
 order_id bigint PRIMARY KEY,
 skill_id bigint NOT NULL,
 skill_version integer NOT NULL,
 title text NOT NULL,
 content text NOT NULL,
 tag text NOT NULL,
 place text NOT NULL,
 starts_at timestamptz NOT NULL,
 ends_at timestamptz NOT NULL,
 note text NOT NULL DEFAULT '',
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,skill_id) REFERENCES skills(school,id),
 CHECK(starts_at<ends_at)
);
CREATE INDEX bookings_skill ON bookings(school,skill_id,order_id);
CREATE TABLE booking_terms (
 school varchar(32) NOT NULL,
 order_id bigint NOT NULL REFERENCES bookings(order_id),
 version integer NOT NULL,
 author_id bigint NOT NULL,
 starts_at timestamptz NOT NULL,
 ends_at timestamptz NOT NULL,
 accepted boolean NOT NULL,
 PRIMARY KEY(order_id,version),
 FOREIGN KEY(school,order_id) REFERENCES orders(school,id),
 FOREIGN KEY(school,author_id) REFERENCES accounts(school,id),
 CHECK(starts_at<ends_at)
);
CREATE VIEW service_titles AS
 SELECT school,id,title,'errand' AS kind FROM errands
 UNION ALL SELECT school,order_id,title,'skill' FROM bookings;

CREATE VIEW hall_entries AS
SELECT o.school,o.id,o.version,o.payer_id AS owner_id,o.amount_fen,o.deadline,e.title,e.category,
 b.campus_code,b.code AS origin,d.code AS destination_code,b.name AS pickup,d.name AS destination
 FROM orders o JOIN errands e ON e.id=o.id
 JOIN buildings b ON b.school=o.school AND b.code=e.pickup
 JOIN buildings d ON d.school=o.school AND d.code=e.destination
 WHERE o.state='open' AND o.deadline>now()
UNION ALL
SELECT s.school,s.id,s.version,s.provider_id,s.price_fen,t.starts_at,s.title,'skill',
 b.campus_code,b.code,NULL,b.name,s.tag
 FROM skills s JOIN buildings b ON s.school=b.school AND s.building=b.code
 JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 JOIN LATERAL (SELECT starts_at FROM skill_slots t WHERE t.school=s.school AND t.skill_id=s.id
 AND starts_at>now() ORDER BY starts_at LIMIT 1) t ON true
 WHERE s.active AND b.enabled AND c.enabled;
