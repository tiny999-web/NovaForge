package store

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"novaforge/internal/models"
)

// Store 封装 SQLite 读写。
// 纯 Go 驱动（glebarez/sqlite，modernc 后端），Windows 上无需 CGO/gcc。
// WAL + busy_timeout 缓解多协程并发写导致的 database is locked。
type Store struct {
	db          *gorm.DB
	DownloadsDir string
}

// Open 打开（必要时创建）数据库与 downloads 目录。
// baseDir 传可执行文件所在目录，保证双击启动时路径不漂移。
func Open(baseDir string) (*Store, error) {
	downloadsDir := filepath.Join(baseDir, "downloads")
	if err := os.MkdirAll(downloadsDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建下载目录失败: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		filepath.Join(baseDir, "novaforge.db"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	if err := db.AutoMigrate(&models.Task{}, &models.Image{}); err != nil {
		return nil, fmt.Errorf("建表失败: %w", err)
	}

	s := &Store{db: db, DownloadsDir: downloadsDir}
	s.recoverInterrupted()
	return s, nil
}

// recoverInterrupted 启动时把上次中断留下的"排队中/生成中"记录标记为失败，
// 避免 UI 出现永远转圈的僵尸卡片。
func (s *Store) recoverInterrupted() {
	s.db.Model(&models.Image{}).
		Where("status IN ?", []string{models.StatusQueued, models.StatusGenerating}).
		Updates(map[string]any{"status": models.StatusFailed, "error_msg": "应用中断，请重试"})
	s.db.Model(&models.Task{}).
		Where("status = ?", models.TaskRunning).
		Update("status", models.TaskPartFailed)
}

// CreateTask 新建任务及其图片记录（同一事务）。
func (s *Store) CreateTask(name string, paramsJSON string, prompts []string) (*models.Task, error) {
	task := &models.Task{
		Name:       name,
		Status:     models.TaskRunning,
		ParamsJSON: paramsJSON,
		Total:      len(prompts),
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(task).Error; err != nil {
			return err
		}
		images := make([]models.Image, len(prompts))
		for i, p := range prompts {
			images[i] = models.Image{
				TaskID: task.ID,
				Index:  i + 1,
				Prompt: p,
				Status: models.StatusQueued,
			}
		}
		return tx.Create(&images).Error
	})
	if err != nil {
		return nil, err
	}
	return task, nil
}

// UpdateImageStatus 写单张图片的状态流转结果。
func (s *Store) UpdateImageStatus(id uint, status, localPath, remoteURL, errMsg string) error {
	return s.db.Model(&models.Image{ID: id}).
		Updates(map[string]any{
			"status":     status,
			"local_path": localPath,
			"remote_url": remoteURL,
			"error_msg":  errMsg,
		}).Error
}

// RefreshTaskCounters 用 SQL 聚合刷新任务的成功/失败计数并收敛任务状态。
// 计数在 SQL 层完成，避免多协程读-改-写竞态。
func (s *Store) RefreshTaskCounters(taskID uint) (*models.Task, error) {
	err := s.db.Exec(`UPDATE tasks SET
		done   = (SELECT COUNT(*) FROM images WHERE task_id = ? AND status = ?),
		failed = (SELECT COUNT(*) FROM images WHERE task_id = ? AND status = ?)
		WHERE id = ?`,
		taskID, models.StatusSuccess, taskID, models.StatusFailed, taskID).Error
	if err != nil {
		return nil, err
	}

	var task models.Task
	if err := s.db.First(&task, taskID).Error; err != nil {
		return nil, err
	}
	if task.Done+task.Failed >= task.Total {
		status := models.TaskCompleted
		if task.Failed > 0 {
			status = models.TaskPartFailed
		}
		s.db.Model(&task).Update("status", status)
		task.Status = status
	}
	return &task, nil
}

// GetTask 取任务。
func (s *Store) GetTask(id uint) (*models.Task, error) {
	var t models.Task
	if err := s.db.First(&t, id).Error; err != nil {
		return nil, err
	}
	return &t, nil
}

// ListTasks 历史任务列表，新的在前。
func (s *Store) ListTasks() ([]models.Task, error) {
	var ts []models.Task
	err := s.db.Order("id DESC").Find(&ts).Error
	return ts, err
}

// ListTaskImages 取任务下全部图片记录。
func (s *Store) ListTaskImages(taskID uint) ([]models.Image, error) {
	var is []models.Image
	err := s.db.Where("task_id = ?", taskID).Order("img_index ASC").Find(&is).Error
	return is, err
}

// GetImage 取单张图片。
func (s *Store) GetImage(id uint) (*models.Image, error) {
	var i models.Image
	if err := s.db.First(&i, id).Error; err != nil {
		return nil, err
	}
	return &i, nil
}

// Close 关闭底层连接（测试与优雅退出用）。
func (s *Store) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// DeleteTask 删除任务及图片记录（事务），并尽力清理对应图片文件。
func (s *Store) DeleteTask(taskID uint) error {
	var imgs []models.Image
	if err := s.db.Where("task_id = ?", taskID).Find(&imgs).Error; err != nil {
		return err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("task_id = ?", taskID).Delete(&models.Image{}).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Task{}, taskID).Error
	})
	if err != nil {
		return err
	}
	// 文件清理尽力而为，失败不影响删除结果
	for _, im := range imgs {
		if im.LocalPath != "" {
			_ = os.Remove(filepath.Join(s.DownloadsDir, im.LocalPath))
		}
	}
	return nil
}
