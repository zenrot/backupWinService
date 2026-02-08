package config

import (
	"fmt"
	"os"

	"github.com/goccy/go-yaml"
)

type Config struct {
	SourceDir     string   `yaml:"source_dir"`
	BackupDir     string   `yaml:"backup_dir"`
	ArchiveName   string   `yaml:"archive_name"`
	FileMasks     []string `yaml:"file_masks"`
	CheckInterval int      `yaml:"check_interval"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}
	var config Config
	err = yaml.Unmarshal(data, &config)
	if err != nil {
		return nil, fmt.Errorf("failed to unmarshal config file: %w", err)
	}

	if config.CheckInterval == 0 {
		config.CheckInterval = 60 // minute default
	}
	return &config, nil
}
