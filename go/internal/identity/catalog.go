package identity

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"campushub/internal/request"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type catalogChange struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Code    string `json:"code"`
	Campus  string `json:"campus"`
	Area    string `json:"area"`
	Enabled *bool  `json:"enabled"`
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}
type catalogItem struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Code    string `json:"code"`
	Campus  string `json:"campus"`
	Area    string `json:"area"`
	Enabled bool   `json:"enabled"`
	Version int    `json:"version"`
}
type catalogEvent struct {
	Deleted   bool      `json:"deleted,omitempty"`
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	Target    string    `json:"target"`
	Reason    string    `json:"reason"`
	ActorID   int64     `json:"actorId,string"`
	Previous  *bool     `json:"previous"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"createdAt"`
}
type catalogCampus struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
type catalogView struct {
	Campuses []catalogCampus `json:"campuses"`
	Items    []catalogItem   `json:"items"`
	History  []catalogEvent  `json:"history"`
}

func (s *Service) catalog(ctx context.Context, p Principal) (catalogView, error) {
	if err := p.Authorize(s.school, ManageCatalog); err != nil {
		return catalogView{}, err
	}
	return s.repo.catalog(ctx, s.school)
}

func (r repository) catalog(ctx context.Context, school string) (catalogView, error) {
	out := catalogView{Items: []catalogItem{}, History: []catalogEvent{}}
	db := r.db.WithContext(ctx)
	out.Campuses = []catalogCampus{}
	if err := db.Raw("SELECT code,name FROM campuses WHERE school=? AND enabled ORDER BY code", school).Scan(&out.Campuses).Error; err != nil {
		return out, err
	}
	err := db.Raw(`SELECT 'building' AS kind,code,campus_code AS campus,area,name,enabled,version FROM buildings WHERE school=? AND deleted_at IS NULL
 UNION ALL SELECT 'campus',code,'','',name,enabled,version FROM campuses WHERE school=?
 UNION ALL SELECT 'tag','','','',name,enabled,version FROM skill_tags WHERE school=? AND deleted_at IS NULL
 UNION ALL SELECT 'word','','','',word,enabled,version FROM filter_words WHERE school=? AND deleted_at IS NULL ORDER BY kind,campus,area,name`, school, school, school, school).Scan(&out.Items).Error
	if err == nil {
		err = db.Raw("SELECT kind,name,target,actor_id,reason,previous,enabled,deleted,created_at FROM catalog_log WHERE school=? ORDER BY id DESC LIMIT 50", school).Scan(&out.History).Error
	}
	return out, err
}

func (s *Service) changeCatalog(ctx context.Context, p Principal, key string, in catalogChange) (catalogItem, error) {
	var out catalogItem
	if err := p.Authorize(s.school, ManageCatalog); err != nil {
		return out, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Area = strings.TrimSpace(in.Area)
	in.Reason = strings.TrimSpace(in.Reason)
	if !identifier.MatchString(key) || in.Enabled == nil || in.Version < 0 || in.Reason == "" || utf8.RuneCountInString(in.Reason) > 500 || strings.ContainsRune(in.Name+in.Area+in.Reason, 0) {
		return out, errInput
	}
	if in.Version == 0 && !*in.Enabled {
		return out, errInput
	}
	switch in.Kind {
	case "campus":
		if !identifier.MatchString(in.Code) || !recordText(in.Name, 64) || in.Area != "" || in.Campus != "" {
			return out, errInput
		}
	case "word", "tag":
		if in.Kind == "tag" && utf8.RuneCountInString(in.Name) > 12 {
			return out, errInput
		}
		if in.Name == "" || in.Code != "" || in.Area != "" || in.Campus != "" {
			return out, errInput
		}
	case "building":
		if !identifier.MatchString(in.Code) {
			return out, errInput
		}
		if in.Version == 0 {
			if !identifier.MatchString(in.Campus) || in.Area == "" || in.Name == "" || utf8.RuneCountInString(in.Area) > 64 {
				return out, errInput
			}
		} else if in.Name != "" || in.Campus != "" || in.Area != "" {
			return out, errInput
		}
	default:
		return out, errInput
	}
	if in.Version == 0 && utf8.RuneCountInString(in.Name) > 64 {
		return out, errInput
	}
	err := s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		out, err = request.Once(tx, request.Key{School: s.school, ActorID: p.ID, Action: string(ManageCatalog), RequestID: key}, in, func() (catalogItem, error) {
			return (repository{tx}).applyCatalog(p, in)
		})
		return err
	})
	return out, err
}

func (r repository) applyCatalog(p Principal, in catalogChange) (catalogItem, error) {
	var out catalogItem
	var res *gorm.DB
	var before *bool
	target := in.Code
	if in.Kind != "building" && in.Kind != "campus" {
		target = in.Name
	}
	if in.Kind == "campus" {
		var err error
		out, before, err = r.changeCampus(p.School, in)
		if err != nil {
			return out, err
		}
	} else if in.Kind == "tag" {
		if in.Version == 0 {
			res = r.db.Raw(`INSERT INTO skill_tags(school,name) VALUES (?,?) ON CONFLICT(school,name) DO UPDATE
 SET deleted_at=NULL,enabled=true,version=skill_tags.version+1 WHERE skill_tags.deleted_at IS NOT NULL
 RETURNING 'tag' AS kind,name,enabled,version`, p.School, in.Name).Scan(&out)
		} else {
			previous := !*in.Enabled
			before = &previous
			res = r.db.Raw("UPDATE skill_tags SET enabled=?,version=version+1 WHERE school=? AND name=? AND deleted_at IS NULL AND version=? AND enabled=? RETURNING 'tag' AS kind,name,enabled,version", *in.Enabled, p.School, in.Name, in.Version, previous).Scan(&out)
		}
	} else if in.Version == 0 {
		if in.Kind == "word" {
			// 串行化同校新增，避免大小写变体重复，不改写升级前的存量词条。
			if err := r.db.Exec("SELECT code FROM schools WHERE code=? FOR NO KEY UPDATE", p.School).Error; err != nil {
				return out, err
			}
			res = r.db.Raw(`INSERT INTO filter_words(school,word) SELECT ?,? WHERE NOT EXISTS
 (SELECT FROM filter_words WHERE school=? AND deleted_at IS NULL AND lower(word)=lower(?))
 ON CONFLICT(school,word) DO UPDATE SET deleted_at=NULL,enabled=true,version=filter_words.version+1
 WHERE filter_words.deleted_at IS NOT NULL
 RETURNING 'word' AS kind,word AS name,enabled,version`, p.School, in.Name, p.School, in.Name).Scan(&out)
		} else {
			// 与删除串行，确保删除后重新使用楼栋编码时只能取得更高的版本。
			if err := r.db.Exec("SELECT code FROM schools WHERE code=? FOR NO KEY UPDATE", p.School).Error; err != nil {
				return out, err
			}
			var valid bool
			if err := r.db.Raw("SELECT enabled FROM campuses WHERE school=? AND code=? AND enabled FOR SHARE", p.School, in.Campus).Scan(&valid).Error; err != nil {
				return out, err
			}
			if !valid {
				return out, errInput
			}
			res = r.db.Raw(`INSERT INTO buildings(school,code,campus_code,area,name,version)
 VALUES (?,?,?,?,?,(SELECT coalesce(max(version),0)+1 FROM catalog_log WHERE school=? AND kind='building' AND target=?))
 ON CONFLICT(school,code) DO UPDATE SET deleted_at=NULL,enabled=true,version=buildings.version+1
 WHERE buildings.deleted_at IS NOT NULL AND buildings.campus_code=excluded.campus_code
 AND buildings.area=excluded.area AND buildings.name=excluded.name
 RETURNING 'building' AS kind,code,campus_code AS campus,area,name,enabled,version`, p.School, in.Code, in.Campus, in.Area, in.Name, p.School, in.Code).Scan(&out)
		}
	} else {
		previous := !*in.Enabled
		before = &previous
		if in.Kind == "word" {
			res = r.db.Raw(`UPDATE filter_words SET enabled=?,version=version+1 WHERE school=? AND word=? AND deleted_at IS NULL AND version=? AND enabled=?
 RETURNING 'word' AS kind,word AS name,enabled,version`, *in.Enabled, p.School, in.Name, in.Version, previous).Scan(&out)
		} else {
			res = r.db.Raw(`UPDATE buildings SET enabled=?,version=version+1 WHERE school=? AND code=? AND deleted_at IS NULL AND version=? AND enabled=?
 RETURNING 'building' AS kind,code,campus_code AS campus,area,name,enabled,version`, *in.Enabled, p.School, in.Code, in.Version, previous).Scan(&out)
		}
	}
	if res != nil && res.Error != nil {
		return out, res.Error
	}
	if res != nil && res.RowsAffected != 1 {
		return out, errConflict
	}
	err := r.db.Exec(`INSERT INTO catalog_log(school,actor_id,kind,target,name,reason,previous,enabled,version)
 VALUES(?,?,?,?,?,?,?,?,?)`, p.School, p.ID, in.Kind, target, out.Name, in.Reason, before, out.Enabled, out.Version).Error
	return out, err
}

func (r repository) changeCampus(school string, in catalogChange) (catalogItem, *bool, error) {
	var out catalogItem
	// 名称检查与写入串行，避免两个管理员同时新增或改成相同校区名。
	if err := r.db.Exec("SELECT code FROM schools WHERE code=? FOR NO KEY UPDATE", school).Error; err != nil {
		return out, nil, err
	}
	var taken bool
	if err := r.db.Raw("SELECT EXISTS(SELECT FROM campuses WHERE school=? AND code<>? AND lower(name)=lower(?))", school, in.Code, in.Name).Scan(&taken).Error; err != nil {
		return out, nil, err
	}
	if taken {
		return out, nil, errConflict
	}
	var previous *bool
	var res *gorm.DB
	if in.Version == 0 {
		// 允许重新使用已删除的校区编码，但不能让旧页面的版本号再次有效。
		res = r.db.Raw(`INSERT INTO campuses(school,code,name,version)
 VALUES (?,?,?,(SELECT coalesce(max(version),0)+1 FROM catalog_log WHERE school=? AND kind='campus' AND target=?))
 ON CONFLICT DO NOTHING RETURNING 'campus' AS kind,code,name,enabled,version`, school, in.Code, in.Name, school, in.Code).Scan(&out)
	} else {
		var current catalogItem
		res = r.db.Raw("SELECT name,enabled FROM campuses WHERE school=? AND code=? AND version=? FOR UPDATE", school, in.Code, in.Version).Scan(&current)
		if res.Error != nil {
			return out, nil, res.Error
		}
		if res.RowsAffected != 1 || current.Name == in.Name && current.Enabled == *in.Enabled {
			return out, nil, errConflict
		}
		previous = &current.Enabled
		res = r.db.Raw(`UPDATE campuses SET name=?,enabled=?,version=version+1 WHERE school=? AND code=? AND version=?
 RETURNING 'campus' AS kind,code,name,enabled,version`,
			in.Name, *in.Enabled, school, in.Code, in.Version).Scan(&out)
	}
	if res.Error != nil {
		return out, nil, res.Error
	}
	if res.RowsAffected != 1 {
		return out, nil, errConflict
	}
	return out, previous, nil
}

var errCampusLinked = errors.New("campus_in_use")

type campusRemoval struct {
	Version int    `json:"version"`
	Reason  string `json:"reason"`
}
type campusRemoved struct {
	Code    string `json:"code"`
	Deleted bool   `json:"deleted"`
}

func (s *Service) deleteCampus(ctx context.Context, p Principal, code, key string, in campusRemoval) (campusRemoved, error) {
	var out campusRemoved
	if err := p.Authorize(s.school, ManageAdmins); err != nil {
		return out, err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !identifier.MatchString(key) || !identifier.MatchString(code) || in.Version <= 0 || !recordText(in.Reason, 500) {
		return out, errInput
	}
	err := s.repo.transaction(ctx, func(r repository) error {
		var err error
		payload := struct {
			Code   string
			Change campusRemoval
		}{code, in}
		out, err = request.Once(r.db, request.Key{School: p.School, ActorID: p.ID, Action: "campus.delete", RequestID: key}, payload, func() (campusRemoved, error) {
			return r.removeCampus(p, code, in)
		})
		return err
	})
	return out, err
}

func (r repository) removeCampus(p Principal, code string, in campusRemoval) (campusRemoved, error) {
	var out campusRemoved
	if err := r.db.Exec("SELECT code FROM schools WHERE code=? FOR NO KEY UPDATE", p.School).Error; err != nil {
		return out, err
	}
	var row catalogItem
	res := r.db.Raw("SELECT name,enabled,version FROM campuses WHERE school=? AND code=? FOR UPDATE", p.School, code).Scan(&row)
	if res.Error != nil {
		return out, res.Error
	}
	if res.RowsAffected == 0 {
		return out, errMissing
	}
	if row.Version != in.Version {
		return out, errConflict
	}
	// 楼栋、闲置商品和活动均有同校外键，含已停用记录。直接由数据库防止并发引用穿透。
	if err := r.db.Exec("DELETE FROM campuses WHERE school=? AND code=?", p.School, code).Error; err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23503" {
			return out, errCampusLinked
		}
		return out, err
	}
	err := r.db.Exec(`INSERT INTO catalog_log(school,actor_id,kind,target,name,reason,previous,enabled,version,deleted)
 VALUES(?,?,'campus',?,?,?,?,false,?,true)`, p.School, p.ID, code, row.Name, in.Reason, row.Enabled, row.Version+1).Error
	return campusRemoved{Code: code, Deleted: true}, err
}
