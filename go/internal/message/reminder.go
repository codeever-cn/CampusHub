package message

import (
	"context"
	"gorm.io/gorm"
)

// Remind 对当前履约阶段只提醒一次。跳过正在办理的订单，下一轮再检查。
// 接单截止时间不作为履约时限。技能按约定结束时间，其余阶段按最后一次进度更新时间计算。
func Remind(ctx context.Context, db *gorm.DB, school string) error {
	return db.WithContext(ctx).Exec(`WITH due AS (
 SELECT o.id,o.school,o.payer_id,o.provider_id,o.version,o.state,
 'reminder:'||o.id||':'||o.version AS event_key
 FROM orders o JOIN order_events e ON e.order_id=o.id AND e.version=o.version
 LEFT JOIN bookings b ON b.order_id=o.id
 WHERE o.school=? AND o.state IN ('active','submitted') AND o.provider_id IS NOT NULL
 AND CASE WHEN o.state='active' AND b.ends_at IS NOT NULL THEN b.ends_at
 ELSE e.created_at + interval '24 hours' END<=now()
 AND NOT EXISTS(SELECT FROM deliveries g WHERE g.sale_id=o.id AND o.state='active')
 AND NOT EXISTS(SELECT FROM notifications n WHERE n.school=o.school AND n.account_id=o.provider_id AND n.event_key='reminder:'||o.id||':'||o.version)
 ORDER BY o.id LIMIT 100 FOR UPDATE OF o SKIP LOCKED
 )
 INSERT INTO notifications(school,account_id,event_key,kind,target,target_id)
 SELECT d.school,member,d.event_key,
 CASE WHEN d.state='submitted' THEN 'confirmation_due' ELSE 'overdue' END,'order',d.id
 FROM due d CROSS JOIN LATERAL (VALUES(d.payer_id),(d.provider_id)) users(member)
 WHERE member<>d.payer_id OR d.state<>'submitted' OR NOT EXISTS(SELECT FROM deliveries WHERE child_id=d.id)
 ON CONFLICT DO NOTHING`, school).Error
}
