package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"novaforge/internal/models"
	"novaforge/internal/sensenova"
	"novaforge/internal/store"
)

// App 对前端的绑定入口
type App struct {
	ctx     context.Context
	store   *store.Store
	baseDir string // 可执行文件所在目录，数据库与 downloads 子目录都放这里
}

// NewApp 创建应用。baseDir 为可执行文件所在目录，数据库与 downloads 都放这里。
func NewApp(baseDir string) *App {
	return &App{baseDir: baseDir}
}

// startup 应用启动：打开数据库、恢复中断任务
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	s, err := store.Open(a.baseDir)
	if err != nil {
		wailsruntime.LogErrorf(ctx, "初始化失败: %v", err)
		wailsruntime.MessageDialog(ctx, wailsruntime.MessageDialogOptions{
			Type:    wailsruntime.ErrorDialog,
			Title:   "初始化失败",
			Message: err.Error(),
		})
		wailsruntime.Quit(ctx)
		return
	}
	a.store = s
}

// StartBatchGeneration 创建批量任务并并发生成，立即返回任务记录。
// 进度通过事件推送：image:update（单卡状态）、task:update（进度计数）。
func (a *App) StartBatchGeneration(prompts []string, apiKey string, params models.GenParams) (*models.Task, error) {
	if a.store == nil {
		return nil, fmt.Errorf("应用尚未初始化完成")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("请先填写 API Key")
	}
	if err := params.Validate(); err != nil {
		return nil, err
	}

	// 清洗 prompt：去空白行
	clean := make([]string, 0, len(prompts))
	for _, p := range prompts {
		p = trimSpace(p)
		if p != "" {
			clean = append(clean, p)
		}
	}
	if len(clean) == 0 {
		return nil, fmt.Errorf("至少需要一条非空 Prompt")
	}

	paramsJSON, _ := json.Marshal(params)
	task, err := a.store.CreateTask(taskName(clean), string(paramsJSON), clean)
	if err != nil {
		return nil, fmt.Errorf("创建任务失败: %w", err)
	}

	images, err := a.store.ListTaskImages(task.ID)
	if err != nil {
		return nil, err
	}

	go a.runWorkers(task, params, apiKey, images)
	return task, nil
}

// runWorkers 带缓冲 channel 信号量限制并发，逐张生成。
func (a *App) runWorkers(task *models.Task, params models.GenParams, apiKey string, images []models.Image) {
	sem := make(chan struct{}, params.Concurrency)
	var wg sync.WaitGroup

	for i := range images {
		img := images[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			a.generateOne(task, params, apiKey, &img)
		}()
	}
	wg.Wait()

	// 收尾再推一次任务状态
	if t, err := a.store.RefreshTaskCounters(task.ID); err == nil {
		wailsruntime.EventsEmit(a.ctx, "task:update", t)
	}
}

// generateOne 生成单张图片：置生成中 → 调 API → 落盘 → 更新记录 → 推事件。
func (a *App) generateOne(task *models.Task, params models.GenParams, apiKey string, img *models.Image) {
	img.Status = models.StatusGenerating
	_ = a.store.UpdateImageStatus(img.ID, models.StatusGenerating, "", "", "")
	wailsruntime.EventsEmit(a.ctx, "image:update", *img)

	dest := filepath.Join(a.store.DownloadsDir, fmt.Sprintf("%d_%d.%s", task.ID, img.Index, params.OutputFormat))
	remoteURL, err := sensenova.GenerateAndSave(context.Background(), apiKey, img.Prompt, params, dest)

	status := models.StatusSuccess
	localPath := filepath.Base(dest)
	errMsg := ""
	if err != nil {
		status = models.StatusFailed
		localPath = ""
		errMsg = err.Error()
		if remoteURL != "" {
			errMsg += "（临时链接: " + remoteURL + "）"
		}
	}

	_ = a.store.UpdateImageStatus(img.ID, status, localPath, remoteURL, errMsg)
	img.Status, img.LocalPath, img.RemoteURL, img.ErrorMsg = status, localPath, remoteURL, errMsg
	wailsruntime.EventsEmit(a.ctx, "image:update", *img)

	if t, err := a.store.RefreshTaskCounters(task.ID); err == nil {
		wailsruntime.EventsEmit(a.ctx, "task:update", t)
	}
}

// RetryImage 对失败图片重试，参数沿用任务创建时的快照。
func (a *App) RetryImage(imageID uint, apiKey string) (*models.Image, error) {
	if a.store == nil {
		return nil, fmt.Errorf("应用尚未初始化完成")
	}
	if apiKey == "" {
		return nil, fmt.Errorf("请先填写 API Key")
	}
	img, err := a.store.GetImage(imageID)
	if err != nil {
		return nil, err
	}
	task, err := a.store.GetTask(img.TaskID)
	if err != nil {
		return nil, err
	}
	var params models.GenParams
	if err := json.Unmarshal([]byte(task.ParamsJSON), &params); err != nil {
		return nil, fmt.Errorf("任务参数损坏: %w", err)
	}

	img.Status = models.StatusGenerating
	_ = a.store.UpdateImageStatus(img.ID, models.StatusGenerating, "", "", "")
	wailsruntime.EventsEmit(a.ctx, "image:update", *img)

	go a.generateOne(task, params, apiKey, img)
	return img, nil
}

// GetTasks 历史任务列表。
func (a *App) GetTasks() ([]models.Task, error) {
	return a.store.ListTasks()
}

// GetTaskImages 任务详情的图片列表。
func (a *App) GetTaskImages(taskID uint) ([]models.Image, error) {
	return a.store.ListTaskImages(taskID)
}

// DeleteTask 删除任务（含图片记录与本地文件）。
func (a *App) DeleteTask(taskID uint) error {
	return a.store.DeleteTask(taskID)
}

// OpenImageFolder 在资源管理器中定位图片文件。
func (a *App) OpenImageFolder(imageID uint) error {
	img, err := a.store.GetImage(imageID)
	if err != nil {
		return err
	}
	if img.LocalPath == "" {
		return fmt.Errorf("图片尚未生成到本地")
	}
	full := filepath.Join(a.store.DownloadsDir, img.LocalPath)
	switch runtime.GOOS {
	case "windows":
		// explorer /select, 选中文件；启动失败则退回打开目录
		if cmd := exec.Command("explorer", "/select,", full); cmd.Start() == nil {
			return nil
		}
		return exec.Command("explorer", a.store.DownloadsDir).Start()
	case "darwin":
		return exec.Command("open", "-R", full).Start()
	default:
		return exec.Command("xdg-open", a.store.DownloadsDir).Start()
	}
}

// taskName 用首条 prompt 截断做任务名。
func taskName(prompts []string) string {
	r := []rune(prompts[0])
	if len(r) > 12 {
		return string(r[:12]) + "…"
	}
	return string(r)
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\v' || b == '\f'
}
