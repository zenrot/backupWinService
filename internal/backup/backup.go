package backup

import (
	"BackupService/internal/config"
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

type Info struct {
	Path    string
	Size    int64
	ModTime time.Time
}

func CreateBackup(config *config.Config) error {

	err := os.MkdirAll(config.BackupDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create backup directory: %v", err)
	}

	archivePath := filepath.Join(config.BackupDir, config.ArchiveName)
	tempPath := archivePath + ".tmp"

	err = createArchive(config.SourceDir, tempPath, config.FileMasks, archivePath)

	if err != nil {
		return err
	}

	err = os.Rename(tempPath, archivePath)
	if err != nil {
		os.Remove(tempPath)
		err = os.Rename(tempPath, archivePath)
		if err != nil {
			return fmt.Errorf("failed to replace archive file: %v", err)
		}
	}
	return nil
}

func createArchive(sourceDirectory string, tempPath string, fileMasks []string, existingArchive string) error {
	zipFile, err := os.Create(tempPath)
	if err != nil {
		return fmt.Errorf("failed to create temp file: %v", err)
	}
	defer zipFile.Close()

	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	// существующие файлы
	existingFiles := make(map[string]Info)
	if _, err := os.Stat(existingArchive); err == nil {
		if err := readExistingArchive(existingArchive, existingFiles); err != nil {
			return fmt.Errorf("failed to read existing archive: %v", err)
		}
	}

	// проходим по исходной директории
	return filepath.Walk(sourceDirectory, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}

		relPath, err := filepath.Rel(sourceDirectory, path)
		if err != nil {
			return err
		}

		if !matchesAnyMask(info.Name(), fileMasks) {
			return nil
		}

		// Если файл есть в старом архиве и не изменился — копируем
		if existingFile, ok := existingFiles[relPath]; ok {
			if info.ModTime().Equal(existingFile.ModTime) && info.Size() == existingFile.Size {
				if err := copyFileFromExistingArchive(existingArchive, relPath, zipWriter, info); err == nil {
					return nil
				}
				// Если копирование не удалось — добавляем новый файл
			}
		}

		return addFileToArchive(path, relPath, zipWriter, info)
	})
}

func addFileToArchive(fullPath, relPath string, zipWriter *zip.Writer, info os.FileInfo) error {
	file, err := os.Open(fullPath)
	if err != nil {
		return fmt.Errorf("failed to open file %s: %v", fullPath, err)
	}
	defer file.Close()

	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = relPath
	header.Method = zip.Deflate

	writer, err := zipWriter.CreateHeader(header)
	if err != nil {
		return err
	}

	_, err = io.Copy(writer, file)
	return err
}

func copyFileFromExistingArchive(existingArchive, fileName string, zipWriter *zip.Writer, info os.FileInfo) error {
	reader, err := zip.OpenReader(existingArchive)
	if err != nil {
		return fmt.Errorf("failed to open existing archive: %v", err)
	}
	defer reader.Close()

	for _, f := range reader.File {
		if f.Name == fileName {
			src, err := f.Open()
			if err != nil {
				return err
			}
			defer src.Close()

			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = fileName
			header.Method = f.Method

			dst, err := zipWriter.CreateHeader(header)
			if err != nil {
				return err
			}

			_, err = io.Copy(dst, src)
			return err
		}
	}
	return fmt.Errorf("file %s not found in existing archive", fileName)
}

func readExistingArchive(existingArchive string, existingFiles map[string]Info) error {
	reader, err := zip.OpenReader(existingArchive)
	if err != nil {
		return err
	}
	defer reader.Close()
	for _, file := range reader.File {
		existingFiles[file.Name] = Info{
			Path:    file.Name,
			Size:    int64(file.UncompressedSize64),
			ModTime: file.Modified,
		}
	}
	return nil
}

func matchesAnyMask(fileName string, masks []string) bool {
	for _, mask := range masks {
		matched, err := filepath.Match(mask, fileName)
		if err != nil {
			continue
		}
		if matched {
			return true
		}
	}
	return false
}
