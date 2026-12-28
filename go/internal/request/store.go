// Package request 在调用方事务内保存幂等结果。只传入业务参数，禁止记录凭据。
package request

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

var ErrConflict = errors.New("idempotency_conflict")

type Key struct {
	School            string
	ActorID           int64
	Action, RequestID string
}

// Once 在发生错误时要求调用方回滚事务，同号并发由唯一约束串行化。
func Once[T any](tx *gorm.DB, key Key, payload any, apply func() (T, error)) (T, error) {
	var result T
	data, err := json.Marshal(payload)
	if err != nil {
		return result, err
	}
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(data))
	res := tx.Exec("INSERT INTO requests(school,actor_id,action,request_id,payload_hash) VALUES (?,?,?,?,?) ON CONFLICT DO NOTHING", key.School, key.ActorID, key.Action, key.RequestID, fingerprint)
	if res.Error != nil {
		return result, res.Error
	}
	if res.RowsAffected == 0 {
		var old struct{ PayloadHash, Result string }
		err = tx.Raw("SELECT payload_hash,result::text FROM requests WHERE school=? AND actor_id=? AND action=? AND request_id=?", key.School, key.ActorID, key.Action, key.RequestID).Scan(&old).Error
		if err != nil {
			return result, err
		}
		if old.PayloadHash != fingerprint {
			return result, ErrConflict
		}
		err = json.Unmarshal([]byte(old.Result), &result)
		return result, err
	}
	result, err = apply()
	if err != nil {
		return result, err
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	err = tx.Exec("UPDATE requests SET result=?::jsonb WHERE school=? AND actor_id=? AND action=? AND request_id=?", string(encoded), key.School, key.ActorID, key.Action, key.RequestID).Error
	return result, err
}
