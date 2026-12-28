package identity

import (
	"context"
	"errors"
)

type documentRequest struct {
	Version int `json:"version"`
}

type documentResponse struct {
	IDNumber string `json:"idNumber"`
}

func (s *Service) documentNumber(row rosterEntry) (string, error) {
	if len(row.DocumentCipher) == 0 {
		return "", errMissing
	}
	box, err := s.rosterCipher("roster-document-key")
	if err != nil {
		return "", err
	}
	plain, err := box.Open(nil, nil, row.DocumentCipher, []byte(row.DocumentDigest))
	if err != nil {
		return "", err
	}
	doc := string(plain)
	if !documentFormat.MatchString(doc) || s.mac("document", doc) != row.DocumentDigest {
		return "", errors.New("document mismatch")
	}
	return doc, nil
}

// 每次主动查阅都验证权限和名册版本。审计写入失败时不返回明文。
func (s *Service) revealStudentDocument(ctx context.Context, p Principal, id int64, in documentRequest) (documentResponse, error) {
	if err := s.recordAccess(p); err != nil {
		return documentResponse{}, err
	}
	if id <= 0 || in.Version < 1 {
		return documentResponse{}, errInput
	}
	var out documentResponse
	err := s.repo.transaction(ctx, func(r repository) error {
		row, err := r.recordByID(ctx, p.School, id, true)
		if err != nil {
			return err
		}
		if row.Version != in.Version {
			return errConflict
		}
		doc, err := s.documentNumber(row)
		if err != nil {
			return err
		}
		if err = r.logDocumentView(p, id, row.Version); err != nil {
			return err
		}
		out.IDNumber = doc
		return nil
	})
	if err != nil {
		return documentResponse{}, err
	}
	return out, nil
}

func (r repository) logDocumentView(p Principal, id int64, version int) error {
	return r.db.Exec(`INSERT INTO student_document_views(school,roster_id,version,actor_id)
 VALUES (?,?,?,?)`, p.School, id, version, p.ID).Error
}
