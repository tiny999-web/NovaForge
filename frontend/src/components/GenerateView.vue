<script setup>
import { ref, computed, onMounted } from "vue";
import { StartBatchGeneration, GetTaskImages, RetryImage, OpenImageFolder } from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime/runtime";

const API_KEY_STORE = "novaforge_api_key";

// ---------- 所有请求参数均从列表/开关选择，无自由填写 ----------
const SIZES = [
  { v: "2048x2048", label: "2048 × 2048（1:1 · 2K）" },
  { v: "2720x1536", label: "2720 × 1536（16:9 · 2K）" },
  { v: "1536x2720", label: "1536 × 2720（9:16 · 2K）" },
  { v: "1664x2496", label: "1664 × 2496（2:3 · 2K）" },
  { v: "2496x1664", label: "2496 × 1664（3:2 · 2K）" },
  { v: "4096x4096", label: "4096 × 4096（1:1 · 4K）" },
];
const RESPONSE_FORMATS = [
  { v: "b64_json", label: "Base64 直返（无需下载，更稳）" },
  { v: "url", label: "临时 URL（24h 有效，走下载）" },
];
const OUTPUT_FORMATS = ["png", "jpeg", "webp"].map((v) => ({ v, label: v.toUpperCase() }));
const CONCURRENCY = [1, 2, 3, 5].map((v) => ({ v, label: `${v} 并发` }));

const apiKey = ref(localStorage.getItem(API_KEY_STORE) ?? "");
const promptText = ref("");
const params = ref({
  size: "2048x2048",
  responseFormat: "b64_json",
  outputFormat: "png",
  watermark: false,
  selfCorrection: true,
  promptExtend: true,
  concurrency: 3,
});

const task = ref(null);
const images = ref([]);
const running = ref(false);
const errorMsg = ref("");
const lightbox = ref(null);

const promptCount = computed(() =>
  promptText.value.split("\n").filter((l) => l.trim() !== "").length
);
const finished = computed(() =>
  task.value ? task.value.done + task.value.failed : 0
);
const progressPct = computed(() =>
  task.value && task.value.total > 0
    ? Math.round((finished.value / task.value.total) * 100)
    : 0
);

function saveApiKey() {
  localStorage.setItem(API_KEY_STORE, apiKey.value.trim());
}

async function start() {
  errorMsg.value = "";
  if (running.value) return;
  if (!apiKey.value.trim()) {
    errorMsg.value = "请先填写商汤 SenseNova API Key";
    return;
  }
  if (promptCount.value === 0) {
    errorMsg.value = "请至少输入一条非空 Prompt（每行一条）";
    return;
  }
  saveApiKey();
  try {
    const prompts = promptText.value.split("\n");
    task.value = await StartBatchGeneration(prompts, apiKey.value.trim(), params.value);
    images.value = await GetTaskImages(task.value.id);
    running.value = true;
  } catch (e) {
    errorMsg.value = String(e);
  }
}

async function retry(img) {
  errorMsg.value = "";
  if (!apiKey.value.trim()) {
    errorMsg.value = "重试需要 API Key，请先填写";
    return;
  }
  saveApiKey();
  try {
    await RetryImage(img.id, apiKey.value.trim());
    running.value = true; // 计数器未收敛前视为进行中，靠 task:update 事件收敛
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

const STATUS_LABEL = {
  queued: "排队中",
  generating: "生成中",
  success: "成功",
  failed: "失败",
};

onMounted(() => {
  EventsOn("image:update", (img) => {
    const idx = images.value.findIndex((i) => i.id === img.id);
    if (idx >= 0) images.value[idx] = img;
  });
  EventsOn("task:update", (t) => {
    if (task.value && t.id === task.value.id) {
      task.value = t;
      if (t.done + t.failed >= t.total) running.value = false;
    }
  });
});
</script>

<template>
  <div>
    <!-- 顶部设置区 -->
    <div class="panel">
      <h2>生成设置</h2>
      <div class="form-grid">
        <div class="field">
          <label>API Key（仅存本机 localStorage）</label>
          <input
            type="password"
            v-model="apiKey"
            placeholder="商汤 SenseNova API Key"
            @input="saveApiKey"
          />
        </div>
        <div class="field">
          <label>生成尺寸（从预设选择）</label>
          <select v-model="params.size">
            <option v-for="s in SIZES" :key="s.v" :value="s.v">{{ s.label }}</option>
          </select>
        </div>
        <div class="field">
          <label>返回格式</label>
          <select v-model="params.responseFormat">
            <option v-for="f in RESPONSE_FORMATS" :key="f.v" :value="f.v">{{ f.label }}</option>
          </select>
        </div>
        <div class="field">
          <label>图片格式</label>
          <select v-model="params.outputFormat">
            <option v-for="f in OUTPUT_FORMATS" :key="f.v" :value="f.v">{{ f.label }}</option>
          </select>
        </div>
        <div class="field">
          <label>本地并发数（防 API 频控）</label>
          <select v-model.number="params.concurrency">
            <option v-for="c in CONCURRENCY" :key="c.v" :value="c.v">{{ c.label }}</option>
          </select>
        </div>
        <div class="field">
          <label>开关项</label>
          <div class="switch-row">
            <span>水印</span>
            <label class="switch"><input type="checkbox" v-model="params.watermark" /><i></i></label>
          </div>
          <div class="switch-row">
            <span>自修正（提升文字准确性）</span>
            <label class="switch"><input type="checkbox" v-model="params.selfCorrection" /><i></i></label>
          </div>
          <div class="switch-row">
            <span>Prompt 自动润色</span>
            <label class="switch"><input type="checkbox" v-model="params.promptExtend" /><i></i></label>
          </div>
        </div>
      </div>
    </div>

    <!-- Prompt 输入区 -->
    <div class="panel">
      <h2>Prompt 列表（每行一条，支持批量粘贴）</h2>
      <textarea
        v-model="promptText"
        placeholder="一位气质温婉的年轻女孩身穿浅色亚麻长裙……&#10;山海经异兽，九尾狐，工笔画风格……"
      ></textarea>
      <div style="display: flex; align-items: center; gap: 16px; margin-top: 12px">
        <span class="hint">共 {{ promptCount }} 条 prompt</span>
        <button class="btn primary" :disabled="running" @click="start">
          {{ running ? "生成中…" : "开始批量生成" }}
        </button>
        <span v-if="running" class="hint">任务进行中，可切到历史记录页，进度不会丢失</span>
      </div>
      <div v-if="errorMsg" class="error-banner">{{ errorMsg }}</div>
    </div>

    <!-- 进度 + 卡片墙 -->
    <div v-if="task" class="panel">
      <h2>任务 #{{ task.id }}：{{ task.name }}</h2>
      <div class="progress-row">
        <div class="progress-track">
          <div class="progress-fill" :style="{ width: progressPct + '%' }"></div>
        </div>
        <span class="progress-text">
          {{ finished }} / {{ task.total }}
          <template v-if="task.failed > 0">，失败 {{ task.failed }}</template>
        </span>
      </div>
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

    <div v-else class="empty">在上方粘贴 Prompt（每行一条）开始批量生成<br />图片将保存到程序目录的 downloads 文件夹</div>

    <div v-if="lightbox" class="lightbox" @click="lightbox = null">
      <img :src="lightbox" />
    </div>
  </div>
</template>
