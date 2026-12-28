package campus

import (
	"context"

	"gorm.io/gorm"
)

type Building struct {
	Code string `json:"code"`
	Area string `json:"area"`
	Name string `json:"name"`
}
type Campus struct {
	Latitude     float64    `json:"latitude"`
	Longitude    float64    `json:"longitude"`
	RadiusMeters int        `json:"radiusMeters"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	Buildings    []Building `json:"buildings"`
}

type repository struct{ db *gorm.DB }
type Service struct{ repo repository }

func NewService(db *gorm.DB) Service { return Service{repository{db}} }

type row struct {
	Latitude, Longitude              float64
	RadiusMeters                     int
	Code, Name                       string
	BuildingCode, BuildingName, Area string
}

func (r repository) list(ctx context.Context, school string) ([]row, error) {
	var rows []row
	err := r.db.WithContext(ctx).Raw(`SELECT c.code,c.name,c.latitude,c.longitude,c.radius_meters,b.code AS building_code,b.name AS building_name,b.area
 FROM campuses c LEFT JOIN buildings b ON c.school=b.school AND c.code=b.campus_code AND b.enabled
 WHERE c.school=? AND c.enabled ORDER BY c.code,b.area,b.code`, school).Scan(&rows).Error
	return rows, err
}

// List 的学校参数来自会话。停用的地点仅允许通过原记录读取。
func (s Service) List(ctx context.Context, school string) ([]Campus, error) {
	rows, err := s.repo.list(ctx, school)
	if err != nil {
		return nil, err
	}
	items := []Campus{}
	for _, r := range rows {
		if len(items) == 0 || items[len(items)-1].Code != r.Code {
			items = append(items, Campus{Code: r.Code, Name: r.Name, Buildings: []Building{}, Latitude: r.Latitude, Longitude: r.Longitude, RadiusMeters: r.RadiusMeters})
		}
		if r.BuildingCode != "" {
			item := &items[len(items)-1]
			item.Buildings = append(item.Buildings, Building{r.BuildingCode, r.Area, r.BuildingName})
		}
	}
	return items, nil
}
