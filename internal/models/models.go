package models

import "time"

// 图片/任务状态机
const (
	StatusQueued     = "queued"     // 排队中
	StatusGenerating = "generating" // 生成中
	StatusSuccess    = "success"    // 成功
	StatusFailed     = "failed"     // 失败

	TaskRunning    = "running"
	TaskCompleted  = "completed"
	TaskPartFailed = "part_failed" // 有失败项，可重试
)

// Task 批量任务表
type Task struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	ParamsJSON string   `json:"params"` // 生成参数快照，重试时复用
	Total     int       `json:"total"`
	Done      int       `json:"done"`  // 成功数
	Failed    int       `json:"failed"`
	CreatedAt time.Time `json:"createdAt"`
}

// Image 图片表
type Image struct {
	ID        uint      `gorm:"primarykey" json:"id"`
	TaskID    uint      `gorm:"index" json:"taskId"`
	Index     int       `gorm:"column:img_index" json:"index"` // 任务内序号，从 1 开始；index 是 SQL 保留字，列名避开
	Prompt    string    `json:"prompt"`
	Status    string    `json:"status"`
	LocalPath string    `json:"localPath"` // downloads 目录下的相对文件名
	RemoteURL string    `json:"remoteUrl"`
	ErrorMsg  string    `json:"errorMsg"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// GenParams 单次批量生成的参数（前端下拉/开关收集，Go 端白名单校验）
type GenParams struct {
	Size           string `json:"size"`           // 6 个预设之一
	ResponseFormat string `json:"responseFormat"` // b64_json | url
	OutputFormat   string `json:"outputFormat"`   // png | jpeg | webp
	Watermark      bool   `json:"watermark"`
	SelfCorrection bool   `json:"selfCorrection"`
	PromptExtend   bool   `json:"promptExtend"`
	Concurrency    int    `json:"concurrency"` // 本地并发数，1/2/3/5
}

// AllowedSizes 文档建议的 6 个分辨率预设：宽 x 高 ｜ 比例 ｜ 档位
var AllowedSizes = []string{
	"2048x2048",
	"2720x1536",
	"1536x2720",
	"1664x2496",
	"2496x1664",
	"4096x4096",
}

// Validate 校验参数合法性，非法直接拒单
func (p *GenParams) Validate() error {
	switch p.Size {
	case "2048x2048", "2720x1536", "1536x2720", "1664x2496", "2496x1664", "4096x4096":
	default:
		return fmtErr("不支持的尺寸: " + p.Size)
	}
	switch p.ResponseFormat {
	case "b64_json", "url":
	default:
		return fmtErr("不支持的返回格式: " + p.ResponseFormat)
	}
	switch p.OutputFormat {
	case "png", "jpeg", "webp":
	default:
		return fmtErr("不支持的图片格式: " + p.OutputFormat)
	}
	if p.Concurrency < 1 || p.Concurrency > 5 {
		return fmtErr("并发数必须在 1-5 之间")
	}
	return nil
}

type validateError string

func (e validateError) Error() string { return string(e) }

func fmtErr(s string) error { return validateError(s) }
