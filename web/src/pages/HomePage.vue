<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useGidoraProblem } from '../gidora/problem'
import AppButton from '../ui/AppButton.vue'
import EmptyState from '../ui/EmptyState.vue'
import PageHeader from '../ui/PageHeader.vue'
const { t } = useI18n()
const gidoraProblem = useGidoraProblem()
</script>

<template>
  <PageHeader :title="t('home.welcome')" />
  <div role="alert"><p v-if="gidoraProblem" class="mb-4 font-bold text-accent">{{ gidoraProblem }}</p></div>
  <EmptyState :title="t('home.empty')" :text="t('home.emptyText')"><AppButton to="/spaces">{{ t('home.open') }}</AppButton></EmptyState>
</template>
