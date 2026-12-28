package identity

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"
)

type StudentProfile struct {
	Nickname        string   `json:"nickname"`
	Avatar          string   `json:"avatar"`
	Bio             string   `json:"bio"`
	Tags            []string `json:"tags"`
	BuildingCode    string   `json:"buildingCode"`
	BuildingName    string   `json:"buildingName"`
	BuildingEnabled bool     `json:"buildingEnabled"`
}

type profilePatch struct {
	Nickname     *string   `json:"nickname"`
	Avatar       *string   `json:"avatar"`
	Bio          *string   `json:"bio"`
	Tags         *[]string `json:"tags"`
	BuildingCode *string   `json:"buildingCode"`
}

func (r repository) profile(ctx context.Context, p Principal) (StudentProfile, error) {
	var row struct {
		Nickname, Avatar, Bio, Tags, BuildingCode, BuildingName string
		BuildingEnabled                                         bool
	}
	result := StudentProfile{Nickname: "同学", Avatar: "leaf", Tags: []string{}}
	q := r.db.WithContext(ctx).Raw(`SELECT p.nickname,p.avatar,p.bio,p.tags::text,p.building_code,b.name AS building_name,
 coalesce(b.enabled AND c.enabled,false) AS building_enabled FROM profiles p
 LEFT JOIN buildings b ON b.school=p.school AND b.code=p.building_code
 LEFT JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 WHERE p.school=? AND p.account_id=?`, p.School, p.ID).Scan(&row)
	if q.Error != nil || q.RowsAffected == 0 {
		return result, q.Error
	}
	result = StudentProfile{row.Nickname, row.Avatar, row.Bio, nil, row.BuildingCode, row.BuildingName, row.BuildingEnabled}
	err := json.Unmarshal([]byte(row.Tags), &result.Tags)
	return result, err
}

func (r repository) enabledTag(school, name string) error {
	var tag string
	err := r.db.Raw("SELECT name FROM skill_tags WHERE school=? AND name=? AND enabled FOR SHARE", school, name).Scan(&tag).Error
	if err == nil && tag == "" {
		return errInput
	}
	return err
}
func (r repository) storeProfile(p Principal, data StudentProfile, changed bool) error {
	if changed && data.BuildingCode != "" {
		var code string
		err := r.db.Raw(`SELECT b.code FROM buildings b JOIN campuses c ON c.school=b.school AND c.code=b.campus_code
 WHERE b.school=? AND b.code=? AND c.enabled AND b.enabled FOR SHARE`, p.School, data.BuildingCode).Scan(&code).Error
		if err != nil {
			return err
		}
		if code == "" {
			return errInput
		}
	}
	tags, err := json.Marshal(data.Tags)
	if err != nil {
		return err
	}
	return r.db.Exec(`INSERT INTO profiles(school,account_id,nickname,avatar,bio,tags,building_code)
 VALUES(?,?,?,?,?,?::jsonb,NULLIF(?,'')) ON CONFLICT(account_id) DO UPDATE SET
 nickname=excluded.nickname,avatar=excluded.avatar,bio=excluded.bio,tags=excluded.tags,building_code=excluded.building_code`,
		p.School, p.ID, data.Nickname, data.Avatar, data.Bio, string(tags), data.BuildingCode).Error
}

func (s *Service) updateProfile(ctx context.Context, p Principal, in profilePatch) (StudentProfile, error) {
	var out StudentProfile
	err := s.repo.transaction(ctx, func(r repository) error {
		if _, err := r.lockAccount(p.School, p.Role, "", p.ID); err != nil {
			return err
		}
		data, err := r.profile(ctx, p)
		if err != nil {
			return err
		}
		if in.Nickname != nil {
			nickname := strings.TrimSpace(*in.Nickname)
			// 名册姓名可长于自定义昵称，保留原名时仍允许编辑其他资料。
			if nickname != data.Nickname && utf8.RuneCountInString(nickname) > 24 {
				return errInput
			}
			data.Nickname = nickname
		}
		if in.Bio != nil {
			data.Bio = strings.TrimSpace(*in.Bio)
		}
		if in.Avatar != nil {
			data.Avatar = *in.Avatar
		}
		originalTags := data.Tags
		if in.Tags != nil {
			data.Tags = *in.Tags
		}
		if data.Nickname == "" || utf8.RuneCountInString(data.Bio) > 160 || len(data.Tags) > 6 {
			return errInput
		}
		switch data.Avatar {
		case "leaf", "sun", "book":
		default:
			return errInput
		}
		seen := map[string]bool{}
		for i, t := range data.Tags {
			t = strings.TrimSpace(t)
			if t == "" || seen[t] || utf8.RuneCountInString(t) > 12 {
				return errInput
			}
			if !slices.Contains(originalTags, t) {
				if err = r.enabledTag(p.School, t); err != nil {
					return err
				}
			}
			data.Tags[i] = t
			seen[t] = true
		}
		changed := in.BuildingCode != nil && *in.BuildingCode != data.BuildingCode
		if changed {
			data.BuildingCode = *in.BuildingCode
		}
		if err = r.storeProfile(p, data, changed); err != nil {
			return err
		}
		out, err = r.profile(ctx, p)
		return err
	})
	return out, err
}
