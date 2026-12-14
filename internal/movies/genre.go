package movies

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type GenreResponse struct {
	Code  int    `json:"code" doc:"Movie genre code"`
	Label string `json:"label" doc:"Movie genre label"`
}

var genreOptions = []GenreResponse{
	{Code: int(GenreReal), Label: "実写"},
	{Code: int(GenreAnime), Label: "アニメ"},
	{Code: int(GenreOther), Label: "その他"},
}

func Genres() []GenreResponse {
	result := make([]GenreResponse, len(genreOptions))
	copy(result, genreOptions)
	return result
}

type GenreListOutput struct {
	Body []GenreResponse
}

func RegisterGenreRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "listMovieGenres",
		Method:      http.MethodGet,
		Path:        "/api/movie-genres",
		Summary:     "List movie genre codes and labels",
		Tags:        []string{"Movies"},
		Errors:      []int{401},
		Security:    []map[string][]string{{"bearerAuth": {}}},
	}, func(context.Context, *struct{}) (*GenreListOutput, error) {
		return &GenreListOutput{Body: Genres()}, nil
	})
}
