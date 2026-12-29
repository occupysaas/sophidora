<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import PageHeader from '../ui/PageHeader.vue'
const { t } = useI18n()
</script>

<template>
  <PageHeader :title="t('home.welcome')" />
  <EmptyState :title="t('home.empty')" :text="t('home.emptyText')"><AppButton to="/spaces">{{ t('home.open') }}</AppButton></EmptyState>
</template>
