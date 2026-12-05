// Package storage сохраняет загруженные файлы (фотографии объектов) на диск.
// В Docker каталог — именованный том uploads, его же раздаёт Nginx по адресу /uploads/.
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// Disk — файловое хранилище в каталоге dir.
type Disk struct {
	dir string
}

func NewDisk(dir string) *Disk { return &Disk{dir: dir} }

// SavePhoto записывает файл фотографии объекта и возвращает сгенерированное имя.
// Имя случайное: исходное имя файла от пользователя не используется (защита от подмены пути).
func (d *Disk) SavePhoto(propertyID int64, ext string, data []byte) (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	name := hex.EncodeToString(buf) + ext
	return name, d.writePhoto(propertyID, name, data)
}

// SaveDemoPhoto uses a stable, separate name so a retry can reuse the same file.
func (d *Disk) SaveDemoPhoto(propertyID int64, sourceName string, data []byte) (string, error) {
	name := "demo-v1-" + filepath.Base(sourceName)
	return name, d.writePhoto(propertyID, name, data)
}

func (d *Disk) writePhoto(propertyID int64, name string, data []byte) error {
	dir := filepath.Join(d.dir, "properties", fmt.Sprint(propertyID))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, name), data, 0o644)
}

// RemovePhoto удаляет файл; отсутствие файла ошибкой не считается.
func (d *Disk) RemovePhoto(propertyID int64, name string) error {
	err := os.Remove(filepath.Join(d.dir, "properties", fmt.Sprint(propertyID), filepath.Base(name)))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// PhotoURL — адрес, по которому браузер получит файл.
func PhotoURL(propertyID int64, name string) string {
	return fmt.Sprintf("/uploads/properties/%d/%s", propertyID, name)
}
