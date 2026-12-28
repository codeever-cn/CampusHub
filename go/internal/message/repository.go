package message

import (
	"context"
	"gorm.io/gorm"
)

func (r repository) member(a Actor, id int64, lock bool) error {
	sql := "SELECT id FROM orders WHERE school=? AND id=? AND provider_id IS NOT NULL AND (payer_id=? OR provider_id=?)"
	if lock {
		sql += " FOR UPDATE"
	}
	var found int64
	err := r.db.Raw(sql, a.School, id, a.ID, a.ID).Scan(&found).Error
	if err == nil && found == 0 {
		return ErrMissing
	}
	return err
}

func (r repository) list(ctx context.Context, a Actor) ([]Conversation, error) {
	rows := []Conversation{}
	err := r.db.WithContext(ctx).Raw(`SELECT o.id,e.title,coalesce(last.body,'') AS last_text,
 coalesce(last.created_at,o.created_at) AS updated_at,coalesce(p.nickname,'同学') AS nickname,coalesce(p.avatar,'leaf') AS avatar,
 (SELECT count(*) FROM messages m WHERE m.school=o.school AND m.order_id=o.id AND m.sender_id<>? AND m.id>coalesce(mr.message_id,0)) AS unread
 FROM orders o JOIN service_titles e ON e.id=o.id
 LEFT JOIN profiles p ON p.school=o.school AND p.account_id=CASE WHEN o.payer_id=? THEN o.provider_id ELSE o.payer_id END
 LEFT JOIN message_reads mr ON mr.school=o.school AND mr.order_id=o.id AND mr.account_id=?
 LEFT JOIN LATERAL (SELECT body,created_at FROM messages WHERE school=o.school AND order_id=o.id ORDER BY id DESC LIMIT 1) last ON true
 WHERE o.school=? AND o.provider_id IS NOT NULL AND (o.payer_id=? OR o.provider_id=?)
 ORDER BY coalesce(last.created_at,o.created_at) DESC,o.id DESC`, a.ID, a.ID, a.ID, a.School, a.ID, a.ID).Scan(&rows).Error
	return rows, err
}

func (r repository) history(a Actor, id, after, before int64) ([]Text, error) {
	rows := []Text{}
	q := r.db.Table("messages").Select("id,body AS text,sender_id=? AS mine,created_at", a.ID).Where("school=? AND order_id=?", a.School, id)
	if after > 0 {
		q = q.Where("id>?", after).Order("id ASC")
	} else {
		if before > 0 {
			q = q.Where("id<?", before)
		}
		q = q.Order("id DESC")
	}
	err := q.Limit(50).Scan(&rows).Error
	if after == 0 {
		for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
			rows[i], rows[j] = rows[j], rows[i]
		}
	}
	return rows, err
}
func (r repository) previous(a Actor, key string) (Text, error) {
	var out Text
	err := r.db.Raw("SELECT id,order_id,body AS text,true AS mine,created_at FROM messages WHERE school=? AND sender_id=? AND client_msg_id=?", a.School, a.ID, key).Scan(&out).Error
	return out, err
}
func (r repository) checkWords(school, body string) error {
	var blocked bool
	err := r.db.Raw("SELECT EXISTS(SELECT FROM filter_words WHERE school=? AND enabled AND strpos(lower(?),lower(word))>0)", school, body).Scan(&blocked).Error
	if err == nil && blocked {
		return ErrFiltered
	}
	return err
}
func (r repository) insert(a Actor, id int64, in Send) (Text, error) {
	var out Text
	res := r.db.Raw(`INSERT INTO messages(school,order_id,sender_id,client_msg_id,body) VALUES(?,?,?,?,?)
 ON CONFLICT DO NOTHING RETURNING id,body AS text,true AS mine,created_at`, a.School, id, a.ID, in.ClientMsgID, in.Text).Scan(&out)
	if res.Error == nil && res.RowsAffected == 0 {
		return out, ErrConflict
	}
	return out, res.Error
}
func (r repository) advance(a Actor, id, cursor int64) error {
	res := r.db.Exec(`INSERT INTO message_reads(school,order_id,account_id,message_id)
 SELECT school,order_id,?,id FROM messages WHERE school=? AND order_id=? AND id=?
 ON CONFLICT(school,order_id,account_id) DO UPDATE SET message_id=greatest(message_reads.message_id,excluded.message_id)`, a.ID, a.School, id, cursor)
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrMissing
	}
	return res.Error
}
func (r repository) notifications(ctx context.Context, a Actor, before int64) ([]Notification, int64, error) {
	rows := []Notification{}
	var count int64
	base := r.db.WithContext(ctx).Table("notifications").Where("school=? AND account_id=?", a.School, a.ID)
	if err := base.Session(&gorm.Session{}).Where("read_at IS NULL").Count(&count).Error; err != nil {
		return nil, 0, err
	}
	if before > 0 {
		base = base.Where("id<?", before)
	}
	err := base.Select("id,kind,target,target_id,read_at IS NOT NULL AS read,created_at").Order("id DESC").Limit(50).Scan(&rows).Error
	return rows, count, err
}
func (r repository) open(ctx context.Context, a Actor, id int64) (Notification, error) {
	var out Notification
	res := r.db.WithContext(ctx).Raw(`UPDATE notifications n SET read_at=coalesce(read_at,now()) WHERE school=? AND account_id=? AND id=?
 AND (target<>'order' OR EXISTS(SELECT FROM orders o WHERE o.school=n.school AND o.id=n.target_id AND (o.payer_id=n.account_id OR o.provider_id=n.account_id)))
 RETURNING id,kind,target,target_id,true AS read,created_at`, a.School, a.ID, id).Scan(&out)
	if res.Error == nil && res.RowsAffected == 0 {
		return out, ErrMissing
	}
	return out, res.Error
}
