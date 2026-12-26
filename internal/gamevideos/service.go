package gamevideos

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrInvalidGameVideoRequest = errors.New("invalid game video request")

type Service struct {
	repository Repository
	config     Config
	baseURL    *url.URL
}

type Form struct {
	ID            int64      `json:"id"`
	Title         string     `json:"title"`
	Name          *string    `json:"name"`
	FileName      string     `json:"fileName"`
	FileCreatedAt time.Time  `json:"fileCreatedAt"`
	CreatedAt     *time.Time `json:"createdAt"`
	UpdatedAt     *time.Time `json:"updatedAt"`
	VideoURL      string     `json:"videoUrl"`
	CreatedBy     int        `json:"createdBy"`
	UpdatedBy     int        `json:"updatedBy"`
	Version       int        `json:"version"`
}

type Page struct {
	Content          []Form `json:"content"`
	Number           int    `json:"number"`
	Size             int    `json:"size"`
	TotalElements    int64  `json:"totalElements"`
	TotalPages       int64  `json:"totalPages"`
	NumberOfElements int    `json:"numberOfElements"`
	First            bool   `json:"first"`
	Last             bool   `json:"last"`
	Empty            bool   `json:"empty"`
}

func NewService(repository Repository, config Config) (*Service, error) {
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	baseURL, err := url.Parse(config.FileServerBaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse game video file server base URL: %w", err)
	}
	return &Service{repository: repository, config: config, baseURL: baseURL}, nil
}

func (s *Service) List(ctx context.Context, page, size int, title, name *string) (Page, error) {
	if page < 0 || size < 1 || size > 100 ||
		int64(page) > math.MaxInt64/int64(size) {
		return Page{}, ErrInvalidGameVideoRequest
	}
	title = normalize(title)
	name = normalize(name)
	items, total, err := s.repository.List(ctx, title, name, int64(page)*int64(size), size)
	if err != nil {
		return Page{}, err
	}
	content := s.toForms(items)
	totalPages := total / int64(size)
	if total%int64(size) != 0 {
		totalPages++
	}
	return Page{
		Content: content, Number: page, Size: size, TotalElements: total,
		TotalPages: totalPages, NumberOfElements: len(content),
		First: page == 0, Last: int64(page) >= totalPages-1, Empty: len(content) == 0,
	}, nil
}

func (s *Service) Titles(ctx context.Context) ([]string, error) {
	return s.repository.ListTitles(ctx)
}

func (s *Service) Names(ctx context.Context, title *string) ([]string, error) {
	return s.repository.ListNames(ctx, normalize(title))
}

func (s *Service) MaxFileCreatedAt(ctx context.Context) (*time.Time, error) {
	return s.repository.MaxFileCreatedAt(ctx)
}

func (s *Service) Map(ctx context.Context) (map[int64]string, error) {
	items, err := s.repository.ListAllByTitleAndID(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]string, len(items))
	for _, item := range items {
		if _, exists := result[item.ID]; !exists {
			result[item.ID] = item.Title
		}
	}
	return result, nil
}

func (s *Service) TargetMap(ctx context.Context) (map[int64]string, error) {
	items, err := s.repository.ListAllByTitleAndID(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[int64]string, len(items))
	for _, item := range items {
		if _, exists := result[item.ID]; !exists {
			result[item.ID] = targetLabel(item)
		}
	}
	return result, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Form, error) {
	if id <= 0 {
		return Form{}, ErrInvalidGameVideoRequest
	}
	item, err := s.repository.FindByID(ctx, id)
	if err != nil {
		return Form{}, err
	}
	return s.toForm(item), nil
}

func (s *Service) Create(ctx context.Context, title string, name *string, fileName string, fileCreatedAt time.Time, userID int) (Form, error) {
	if !validGameVideo(title, name, fileName, fileCreatedAt) || userID <= 0 {
		return Form{}, ErrInvalidGameVideoRequest
	}
	item, err := s.repository.Create(ctx, strings.TrimSpace(title), normalize(name), strings.TrimSpace(fileName), fileCreatedAt, userID)
	if err != nil {
		return Form{}, err
	}
	return s.toForm(item), nil
}

func (s *Service) Update(ctx context.Context, id int64, title string, name *string, version, userID int) (Form, error) {
	if id <= 0 || version < 0 || userID <= 0 || !validGameVideoMetadata(title, name) {
		return Form{}, ErrInvalidGameVideoRequest
	}
	item, err := s.repository.Update(ctx, id, strings.TrimSpace(title), normalize(name), version, userID)
	if err != nil {
		return Form{}, err
	}
	return s.toForm(item), nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return ErrInvalidGameVideoRequest
	}
	return s.repository.Delete(ctx, id)
}

func validGameVideo(title string, name *string, fileName string, fileCreatedAt time.Time) bool {
	title = strings.TrimSpace(title)
	fileName = strings.TrimSpace(fileName)
	return validGameVideoMetadata(title, name) &&
		fileName != "" && utf8.RuneCountInString(fileName) <= 255 &&
		!fileCreatedAt.IsZero()
}

func validGameVideoMetadata(title string, name *string) bool {
	title = strings.TrimSpace(title)
	return title != "" && utf8.RuneCountInString(title) <= 255 &&
		(name == nil || utf8.RuneCountInString(strings.TrimSpace(*name)) <= 255)
}

func (s *Service) toForms(items []GameVideo) []Form {
	result := make([]Form, 0, len(items))
	for _, item := range items {
		result = append(result, s.toForm(item))
	}
	return result
}

func (s *Service) toForm(item GameVideo) Form {
	return Form{
		ID: item.ID, Title: item.Title, Name: item.Name, FileName: item.FileName,
		FileCreatedAt: item.FileCreatedAt,
		CreatedAt:     item.CreatedAt, UpdatedAt: item.UpdatedAt, VideoURL: s.videoURL(item.FileName),
		CreatedBy: item.CreatedBy, UpdatedBy: item.UpdatedBy, Version: item.Version,
	}
}

func (s *Service) videoURL(fileName string) string {
	result := *s.baseURL
	basePath := strings.TrimRight(result.Path, "/")
	baseEscapedPath := strings.TrimRight(result.EscapedPath(), "/")
	videosPath := strings.Trim(s.config.VideosPath, "/")
	escapedVideosPath := escapePath(videosPath)
	result.Path = basePath + "/" + videosPath + "/" + fileName
	result.RawPath = baseEscapedPath + "/" + escapedVideosPath + "/" + url.PathEscape(fileName)
	return result.String()
}

func normalize(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func escapePath(value string) string {
	segments := strings.Split(value, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	return strings.Join(segments, "/")
}

func targetLabel(item GameVideo) string {
	name := "-"
	if item.Name != nil && strings.TrimSpace(*item.Name) != "" {
		name = *item.Name
	}
	registrationDate := "-"
	if item.CreatedAt != nil {
		registrationDate = item.CreatedAt.Format("2006/01/02")
	}
	return item.Title + " / " + name + " / " + registrationDate
}
