package identity

import (
	"bytes"
	"context"
	"encoding/base64"
	"image/jpeg"
	"strings"
)

type adminProfile struct {
	Nickname string `json:"nickname"`
	Avatar   string `json:"avatar"`
}

type adminProfilePatch struct {
	Nickname *string `json:"nickname"`
	Avatar   *string `json:"avatar"`
}

func (r repository) adminProfile(p Principal) (adminProfile, error) {
	var profile adminProfile
	err := r.db.Table("accounts a").
		Select("coalesce(pr.nickname,a.number) AS nickname, coalesce(pr.avatar,'leaf') AS avatar").
		Joins("LEFT JOIN profiles pr ON pr.school=a.school AND pr.account_id=a.id").
		Where("a.school=? AND a.id=? AND a.role='admin'", p.School, p.ID).Take(&profile).Error
	return profile, err
}

func (r repository) saveAdminProfile(p Principal, profile adminProfile) error {
	return r.db.Exec(`INSERT INTO profiles(school,account_id,nickname,avatar,bio) VALUES(?,?,?,?,'')
 ON CONFLICT(account_id) DO UPDATE SET nickname=excluded.nickname,avatar=excluded.avatar`,
		p.School, p.ID, profile.Nickname, profile.Avatar).Error
}

func normalizeAdminAvatar(value string) (string, error) {
	switch value {
	case "leaf", "sun", "book", "hall", "lake", "square":
		return value, nil
	}
	const prefix = "data:image/jpeg;base64,"
	encoded, ok := strings.CutPrefix(value, prefix)
	if !ok {
		return "", errInput
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > 64<<10 {
		return "", errInput
	}
	// 先限制解码尺寸，再仅从像素重新编码，丢弃元数据和附加内容。
	config, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width != config.Height || config.Width < 1 || config.Width > 192 {
		return "", errInput
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", errInput
	}
	var clean bytes.Buffer
	if err = jpeg.Encode(&clean, img, &jpeg.Options{Quality: 86}); err != nil || clean.Len() > 64<<10 {
		return "", errInput
	}
	return prefix + base64.StdEncoding.EncodeToString(clean.Bytes()), nil
}

func (s *Service) updateAdminProfile(ctx context.Context, p Principal, in adminProfilePatch) (adminProfile, error) {
	var profile adminProfile
	if p.Role != "admin" {
		return profile, errForbidden
	}
	if err := p.Authorize(s.school, ViewSelf); err != nil {
		return profile, err
	}
	if (in.Nickname == nil) == (in.Avatar == nil) {
		return profile, errInput
	}
	if in.Nickname != nil {
		*in.Nickname = strings.TrimSpace(*in.Nickname)
		if !recordText(*in.Nickname, 24) {
			return profile, errInput
		}
	} else {
		avatar, err := normalizeAdminAvatar(*in.Avatar)
		if err != nil {
			return profile, err
		}
		in.Avatar = &avatar
	}
	// 同账号的两次编辑串行合并，修改单个字段不会覆盖另一处的新值。
	err := s.repo.transaction(ctx, func(r repository) error {
		a, err := r.lockAccount(p.School, "admin", "", p.ID)
		if err != nil {
			return err
		}
		if a.MustChangePassword {
			return errChangeRequired
		}
		profile, err = r.adminProfile(p)
		if err != nil {
			return err
		}
		if in.Nickname != nil {
			profile.Nickname = *in.Nickname
		} else {
			profile.Avatar = *in.Avatar
		}
		return r.saveAdminProfile(p, profile)
	})
	return profile, err
}
