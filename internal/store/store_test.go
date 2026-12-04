package store

import (
	"testing"

	"novaforge/internal/models"
)

func TestStoreLifecycle(t *testing.T) {
	baseDir := t.TempDir()
	s, err := Open(baseDir)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	task, err := s.CreateTask("测试任务", `{"size":"2048x2048"}`, []string{"p1", "p2", "p3"})
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.Total != 3 {
		t.Fatalf("total = %d, want 3", task.Total)
	}

	imgs, err := s.ListTaskImages(task.ID)
	if err != nil || len(imgs) != 3 {
		t.Fatalf("images = %d, err=%v", len(imgs), err)
	}

	// 两张成功、一张失败 → 计数与任务状态收敛
	_ = s.UpdateImageStatus(imgs[0].ID, models.StatusSuccess, "t_1.png", "", "")
	_ = s.UpdateImageStatus(imgs[1].ID, models.StatusFailed, "", "", "boom")
	_ = s.UpdateImageStatus(imgs[2].ID, models.StatusSuccess, "t_3.png", "", "")

	updated, err := s.RefreshTaskCounters(task.ID)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if updated.Done != 2 || updated.Failed != 1 {
		t.Fatalf("done=%d failed=%d, want 2/1", updated.Done, updated.Failed)
	}
	if updated.Status != models.TaskPartFailed {
		t.Fatalf("status = %s, want part_failed", updated.Status)
	}

	// 全部成功 → completed
	_ = s.UpdateImageStatus(imgs[1].ID, models.StatusSuccess, "t_2.png", "", "")
	updated, _ = s.RefreshTaskCounters(task.ID)
	if updated.Status != models.TaskCompleted {
		t.Fatalf("status = %s, want completed", updated.Status)
	}

	// 中断恢复：造一条 generating 残留，重开库应被标为 failed
	_, _ = s.CreateTask("中断任务", `{}`, []string{"p"})
	if err := s.db.Model(&models.Image{}).Where("task_id = ?", task.ID+1).
		Update("status", models.StatusGenerating).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	s2, err := Open(baseDir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	rescued, _ := s2.ListTaskImages(task.ID + 1)
	if len(rescued) != 1 || rescued[0].Status != models.StatusFailed {
		t.Fatalf("recovery failed: %+v", rescued)
	}

	// 删除任务
	if err := s2.DeleteTask(task.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	tasks, _ := s2.ListTasks()
	for _, ts := range tasks {
		if ts.ID == task.ID {
			t.Fatal("task not deleted")
		}
	}
}
