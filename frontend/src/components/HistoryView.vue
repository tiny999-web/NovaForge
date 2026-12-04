<script setup>
import { ref, onMounted } from "vue";
import { GetTasks, GetTaskImages, DeleteTask, RetryImage, OpenImageFolder } from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime/runtime";

const API_KEY_STORE = "novaforge_api_key";

const tasks = ref([]);
const current = ref(null); // 当前查看的任务
const images = ref([]);
const errorMsg = ref("");
const lightbox = ref(null);

async function loadTasks() {
  try {
    tasks.value = await GetTasks();
  } catch (e) {
    errorMsg.value = String(e);
  }
}

async function open(t) {
  errorMsg.value = "";
  current.value = t;
  try {
    images.value = await GetTaskImages(t.id);
  } catch (e) {
    errorMsg.value = String(e);
  }
}

function back() {
  current.value = null;
  images.value = [];
  loadTasks();
}

async function remove(t) {
  if (!confirm(`确定删除任务「${t.name}」？\n数据库记录与已下载的图片文件都会被删除。`)) return;
  try {
    await DeleteTask(t.id);
    if (current.value && current.value.id === t.id) back();
    else loadTasks();
  } catch (e) {
    errorMsg.value = String(e);
  }
}

async function retry(img) {
  errorMsg.value = "";
  const key = localStorage.getItem(API_KEY_STORE) ?? "";
  if (!key) {
    errorMsg.value = "重试需要 API Key，请先到「生成」页填写";
    return;
  }
  try {
    await RetryImage(img.id, key);
    const idx = images.value.findIndex((i) => i.id === img.id);
    if (idx >= 0) images.value[idx] = { ...images.value[idx], status: "generating", errorMsg: "" };
  } catch (e) {
    errorMsg.value = String(e);
  }
}

function openFolder(img) {
  OpenImageFolder(img.id).catch((e) => (errorMsg.value = String(e)));
}

function imgSrc(img) {
  return img.localPath ? "/downloads/" + img.localPath : null;
}

function fmtTime(iso) {
  const d = new Date(iso);
  const p = (n) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}

const STATUS_LABEL = {
  queued: "排队中",
  generating: "生成中",
  success: "成功",
  failed: "失败",
};

onMounted(() => {
  loadTasks();
  // 历史页存活期间同步进度（重试、后台任务收尾）
  EventsOn("image:update", (img) => {
    const idx = images.value.findIndex((i) => i.id === img.id);
    if (idx >= 0) images.value[idx] = img;
  });
  EventsOn("task:update", (t) => {
    const idx = tasks.value.findIndex((i) => i.id === t.id);
    if (idx >= 0) tasks.value[idx] = t;
    if (current.value && current.value.id === t.id) current.value = t;
  });
});
</script>

<template>
  <div>
    <!-- 任务详情 -->
    <div v-if="current" class="panel">
      <div style="display: flex; align-items: center; gap: 14px; margin-bottom: 6px">
        <button class="btn small" @click="back">← 返回列表</button>
        <h2 style="margin: 0">
          任务 #{{ current.id }}：{{ current.name }}
          <span class="hint">
            （成功 {{ current.done }} / 失败 {{ current.failed }} / 共 {{ current.total }}，
            {{ fmtTime(current.createdAt) }}）
          </span>
        </h2>
        <button class="btn small danger" style="margin-left: auto" @click="remove(current)">删除任务</button>
      </div>
      <div v-if="errorMsg" class="error-banner">{{ errorMsg }}</div>
      <div class="grid">
        <div v-for="img in images" :key="img.id" class="card">
          <div class="thumb">
            <img
              v-if="imgSrc(img)"
              :src="imgSrc(img)"
              loading="lazy"
              @click="lightbox = imgSrc(img)"
            />
            <div v-else-if="img.status === 'generating'" class="spin"></div>
            <div v-else class="ph">{{ STATUS_LABEL[img.status] }}</div>
          </div>
          <div class="card-body">
            <span class="status-badge" :class="'status-' + img.status">
              #{{ img.index }} {{ STATUS_LABEL[img.status] }}
            </span>
            <div class="card-prompt" :title="img.prompt">{{ img.prompt }}</div>
            <div v-if="img.errorMsg" class="card-error" :title="img.errorMsg">{{ img.errorMsg }}</div>
            <div class="card-actions">
              <button v-if="img.status === 'failed'" class="btn small" @click="retry(img)">重试</button>
              <button v-if="img.localPath" class="btn small" @click="openFolder(img)">打开所在文件夹</button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- 任务列表 -->
    <div v-else class="panel">
      <div style="display: flex; align-items: center">
        <h2>历史任务（{{ tasks.length }}）</h2>
        <button class="btn small" style="margin-left: auto" @click="loadTasks">刷新</button>
      </div>
      <div v-if="errorMsg" class="error-banner">{{ errorMsg }}</div>
      <div v-if="tasks.length === 0" class="empty">还没有任务，去「生成」页开始第一批吧</div>
      <div v-else class="task-list">
        <div v-for="t in tasks" :key="t.id" class="task-item" @click="open(t)">
          <span class="name">#{{ t.id }} {{ t.name }}</span>
          <span class="meta">
            {{ fmtTime(t.createdAt) }} · 成功 {{ t.done }} / 失败 {{ t.failed }} / 共 {{ t.total }}
          </span>
          <button class="btn small danger" @click.stop="remove(t)">删除</button>
        </div>
      </div>
    </div>

    <div v-if="lightbox" class="lightbox" @click="lightbox = null">
      <img :src="lightbox" />
    </div>
  </div>
</template>
