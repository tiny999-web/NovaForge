<script setup>
import { ref } from "vue";
import GenerateView from "./components/GenerateView.vue";
import HistoryView from "./components/HistoryView.vue";

const activeTab = ref("generate");
</script>

<template>
  <div class="topbar">
    <div class="brand">Nova<span>Forge</span> 星芒锻图</div>
    <div class="tabs">
      <button :class="{ active: activeTab === 'generate' }" @click="activeTab = 'generate'">生成</button>
      <button :class="{ active: activeTab === 'history' }" @click="activeTab = 'history'">历史记录</button>
    </div>
  </div>
  <div class="main">
    <KeepAlive>
      <component :is="activeTab === 'generate' ? GenerateView : HistoryView" />
    </KeepAlive>
  </div>
</template>
