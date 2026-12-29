<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import EmptyState from '../ui/EmptyState.vue'
import PageHeader from '../ui/PageHeader.vue'
const { t } = useI18n()
</script>

<template>
  <PageHeader :title="t('home.welcome')" />
  <EmptyState :title="t('home.empty')" :text="t('home.emptyText')" />
</template>
