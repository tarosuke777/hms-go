package gamevideos

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	DefaultFileServerBaseURL = "http://192.168.10.199:8080/"
	DefaultVideosPath        = "videos/"
)

type Config struct {
	FileServerBaseURL string
	VideosPath        string
}

func ConfigFromEnv() Config {
	return Config{
		FileServerBaseURL: envOrDefault("GAME_VIDEO_FILE_SERVER_BASE_URL", DefaultFileServerBaseURL),
		VideosPath:        envOrDefault("GAME_VIDEO_VIDEOS_PATH", DefaultVideosPath),
	}
}

func validateConfig(config Config) error {
	baseURL, err := url.Parse(config.FileServerBaseURL)
	if err != nil || !baseURL.IsAbs() || baseURL.Host == "" ||
		(baseURL.Scheme != "http" && baseURL.Scheme != "https") {
		return fmt.Errorf("invalid game video file server base URL")
	}
	if strings.Trim(config.VideosPath, "/") == "" {
		return fmt.Errorf("game video videos path must not be empty")
	}
	return nil
}

func envOrDefault(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}
