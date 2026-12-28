package identity

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
)

type publishCopy struct {
	Kind      string            `json:"kind"`
	Version   int               `json:"version"`
	Hint      string            `json:"hint"`
	Labels    map[string]string `json:"labels" gorm:"serializer:json"`
	Reason    string            `json:"reason,omitempty"`
	CreatedAt *time.Time        `json:"createdAt,omitempty"`
}
type copyReceipt struct {
	Version int `json:"version"`
}

type publishReset struct {
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}

func (s *Service) resetPublish(ctx context.Context, p Principal, key string, in publishReset) (copyReceipt, error) {
	var out copyReceipt
	if err := p.Authorize(s.school, ManageCatalog); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !identifier.MatchString(key) || !recordText(in.Reason, 200) || in.Version <= 0 || in.Version >= 2147483647 || !slices.Contains([]string{"errand", "talk", "skill", "item"}, in.Kind) {
		return out, errInput
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "catalog.reset", RequestID: key}, in, func() (copyReceipt, error) {
			return r.appendVersion(p, publishCopy{Kind: in.Kind, Version: in.Version, Reason: in.Reason, Labels: map[string]string{}})
		})
		return err
	})
	return out, err
}

func (s *Service) publishCopy(ctx context.Context, p Principal, key string, in publishCopy) (copyReceipt, error) {
	var out copyReceipt
	allowed := map[string][]string{"errand": {"title", "pickup", "destination", "details", "minutes", "price", "take", "buy", "other"}, "skill": {"title", "content", "price", "start", "end"}, "talk": {"body"}, "item": {"title", "condition", "price", "body"}}
	valid := func(v string, n int) bool {
		return strings.TrimSpace(v) != "" && !strings.ContainsAny(v, "\x00\r\n") && utf8.RuneCountInString(v) <= n
	}
	if !identifier.MatchString(key) || in.Version < 0 || in.Version >= 2147483647 || in.CreatedAt != nil || len(in.Labels) == 0 || !valid(in.Hint, 80) || !valid(in.Reason, 200) {
		return out, errInput
	}
	for k, v := range in.Labels {
		limit := 40
		if in.Kind == "errand" && k != "title" {
			limit = 9
			if k == "take" || k == "buy" || k == "other" {
				limit = 5
			}
		}
		if !slices.Contains(allowed[in.Kind], k) || !valid(v, limit) {
			return out, errInput
		}
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "catalog.publish", RequestID: key}, in, func() (copyReceipt, error) {
			return r.appendVersion(p, in)
		})
		return err
	})
	return out, err
}
func (r repository) appendVersion(p Principal, in publishCopy) (copyReceipt, error) {
	labels, err := json.Marshal(in.Labels)
	if err != nil {
		return copyReceipt{}, err
	}
	result := r.db.Exec(`INSERT INTO publish_versions(school,kind,version,hint,labels,reason,actor_id)
 SELECT ?,?,?,?,?,?,? WHERE (SELECT coalesce(max(version),0) FROM publish_versions WHERE school=? AND kind=?)=?
 AND (? OR EXISTS (SELECT FROM publish_versions WHERE school=? AND kind=? AND version=? AND hint<>'')) ON CONFLICT DO NOTHING`, p.School, in.Kind, in.Version+1, in.Hint, string(labels), in.Reason, p.ID, p.School, in.Kind, in.Version, in.Hint != "", p.School, in.Kind, in.Version)
	if result.Error != nil {
		return copyReceipt{}, result.Error
	}
	if result.RowsAffected != 1 {
		return copyReceipt{}, errConflict
	}
	return copyReceipt{in.Version + 1}, nil
}
func (r repository) publishVersions(ctx context.Context, school string, history bool) ([]publishCopy, error) {
	rows := []publishCopy{}
	q := r.db.WithContext(ctx).Table("(?) AS v", r.db.Table("publish_versions").Select("*,row_number() OVER(PARTITION BY kind ORDER BY version DESC) AS seq").Where("school=?", school))
	if history {
		q = q.Select("kind,hint,labels,version,reason,created_at").Where("seq<=20")
	} else {
		q = q.Select("kind,hint,labels,version").Where("seq=1 AND hint<>''")
	}
	err := q.Order("kind,version DESC").Find(&rows).Error
	return rows, err
}

type batchSummary struct {
	ID         int64     `json:"id,string"`
	OperatorID int64     `json:"operatorId,string"`
	RowCount   int       `json:"rowCount"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (r repository) batches(ctx context.Context, school string) ([]batchSummary, error) {
	rows := []batchSummary{}
	err := r.db.WithContext(ctx).Table("import_batches").Select("id,operator_id,row_count,created_at").Where("school=? AND NOT EXISTS (SELECT FROM admin_trash x WHERE x.school=import_batches.school AND x.kind='batch' AND x.target_id=import_batches.id)", school).Order("id DESC").Limit(50).Scan(&rows).Error
	return rows, err
}

type logSummary struct {
	ActorID   int64     `json:"actorId,string"`
	Module    string    `json:"module"`
	Target    string    `json:"target"`
	Result    string    `json:"result"`
	CreatedAt time.Time `json:"createdAt"`
}

func (r repository) logs(ctx context.Context, school string) ([]logSummary, error) {
	rows := []logSummary{}
	// 日志只汇总审计元数据，不跨权限复制案情、私聊证据、名单或财务明细。
	err := r.db.WithContext(ctx).Raw(`SELECT actor_id,module,target,result,created_at FROM (
 SELECT school,operator_id AS actor_id,'名册导入' AS module,id::text AS target,row_count||' 人已入库' AS result,created_at FROM import_batches
 UNION ALL SELECT school,actor_id,'回收站',kind||' / '||target_id,'删除',deleted_at FROM admin_removals
 UNION ALL SELECT school,restored_by,'回收站',kind||' / '||target_id,'恢复',restored_at FROM admin_removals WHERE restored_at IS NOT NULL
 UNION ALL SELECT school,actor_id,'学生资料',roster_id::text,CASE WHEN action='create' THEN '新增学生' WHEN action='delete' THEN '删除学生名册' WHEN action='restore' THEN '恢复学生名册' WHEN identity_changed THEN '更新身份信息' ELSE '更新学籍资料' END,created_at FROM student_record_events WHERE removal_id IS NULL
 UNION ALL SELECT school,actor_id,'证件查阅',roster_id::text,'查看身份证号',created_at FROM student_document_views
 UNION ALL SELECT school,actor_id,'管理员管理',account_id::text,CASE action WHEN 'bootstrap' THEN '初始化校级管理员' WHEN 'create' THEN '新增管理员' WHEN 'permissions' THEN '变更授权' WHEN 'disable' THEN '停用账号' WHEN 'enable' THEN '启用账号' WHEN 'reset' THEN '重置密码' WHEN 'delete' THEN '删除管理员' WHEN 'restore' THEN '恢复管理员' END,created_at FROM manager_events
 UNION ALL SELECT school,actor_id,'学生激活',min(id)::text,'签发激活码 '||count(*)||' 份',issued_at FROM student_activations GROUP BY school,actor_id,request_id,issued_at
 UNION ALL SELECT school,actor_id,'账号限制',account_id::text,CASE WHEN restricted_until IS NULL THEN '解除限制' ELSE '限制新增业务' END,created_at FROM restriction_log
 UNION ALL SELECT school,actor_id,'跑腿审核',order_id::text,CASE WHEN state='cancelled' THEN '取消' ELSE '转入核查' END,created_at FROM moderation_log
 UNION ALL SELECT school,actor_id,'技能审核',skill_id::text,CASE WHEN released THEN '解除限制' ELSE '下架' END,created_at FROM skill_moderations
 UNION ALL SELECT school,actor_id,'圈子审核',post_id::text,'已下架',created_at FROM post_removals
 UNION ALL SELECT school,actor_id,'校内数据',kind||' / '||target,
 CASE WHEN deleted THEN CASE kind WHEN 'building' THEN '删除楼栋' WHEN 'tag' THEN '删除技能标签' WHEN 'word' THEN '删除聊天过滤词' ELSE '删除校区' END
 WHEN kind='campus' AND previous IS NULL THEN '新增校区' WHEN kind='campus' AND previous=enabled THEN '校区更名'
 WHEN enabled THEN '已启用' ELSE '已停用' END,created_at FROM catalog_log
 UNION ALL SELECT school,actor_id,'活动运营',campaign_id::text,CASE WHEN enabled THEN '已上架' ELSE '已下架' END,created_at FROM campaign_events
 UNION ALL SELECT school,actor_id,'发布页',kind,CASE WHEN hint='' THEN '删除配置，恢复默认 V' ELSE '已发布 V' END||version,created_at FROM publish_versions
 UNION ALL SELECT school,resolver_id,'申诉处理',id::text,'已裁定',resolved_at FROM cases WHERE resolved_at IS NOT NULL
 UNION ALL SELECT school,actor_id,'钱包核查',order_id::text,'已记录',created_at FROM wallet_audits
 ) actions WHERE school=? ORDER BY created_at DESC,module,target LIMIT 200`, school).Scan(&rows).Error
	return rows, err
}
