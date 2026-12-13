package trainingmenus

type TargetArea struct {
	ID    int    `json:"id" doc:"Target area ID"`
	Label string `json:"label" doc:"Target area label"`
}

var targetAreas = []TargetArea{
	{ID: 1, Label: "胸"},
	{ID: 2, Label: "肩"},
	{ID: 3, Label: "上腕三頭筋"},
	{ID: 4, Label: "背中"},
	{ID: 5, Label: "上腕二頭筋"},
	{ID: 6, Label: "腹斜筋"},
	{ID: 7, Label: "太もも（大腿四頭筋）・お尻（大臀筋）"},
	{ID: 8, Label: "太もも（大腿四頭筋／ハムストリングス／内転筋群）"},
}

func TargetAreas() []TargetArea {
	result := make([]TargetArea, len(targetAreas))
	copy(result, targetAreas)
	return result
}

func IsValidTargetArea(id int) bool {
	for _, area := range targetAreas {
		if area.ID == id {
			return true
		}
	}
	return false
}
