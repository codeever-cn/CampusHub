package message

import (
	"fmt"

	"gorm.io/gorm"
)

// 站内信直接写入收件箱，不依赖外部投递。调用方传入当前业务事务。
func Notify(tx *gorm.DB, school string, account int64, kind, target string, id int64) error {
	key := fmt.Sprintf("%s:%d:%s", target, id, kind)
	return tx.Exec(`INSERT INTO notifications(school,account_id,event_key,kind,target,target_id)
 VALUES(?,?,?,?,?,?) ON CONFLICT DO NOTHING`, school, account, key, kind, target, id).Error
}

func OrderEvent(tx *gorm.DB, id int64, version int, state string) error {
	key := fmt.Sprintf("order:%d:%d", id, version)
	return tx.Exec(`INSERT INTO notifications(school,account_id,event_key,kind,target,target_id)
 SELECT o.school,u.member,?,?,'order',o.id FROM orders o
 CROSS JOIN LATERAL (VALUES(o.payer_id),(o.provider_id)) u(member)
 WHERE o.id=? AND u.member IS NOT NULL ON CONFLICT DO NOTHING`, key, state, id).Error
}
