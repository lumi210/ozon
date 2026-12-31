import { ref, computed, watch } from 'vue';
import { theme } from 'ant-design-vue';
export const darkMode = ref(localStorage.getItem('ozon-ui-theme') === 'dark');
watch(darkMode, value => {
  document.documentElement.dataset.theme = value ? 'dark' : 'light';
  localStorage.setItem('ozon-ui-theme', value ? 'dark' : 'light');
}, { immediate: true });
export const stitchTheme = computed(() => ({
  algorithm: darkMode.value ? theme.darkAlgorithm : theme.defaultAlgorithm,
  token: {
    colorPrimary: darkMode.value ? '#3b82f6' : '#005bff', colorSuccess: '#16a34a',
    colorWarning: '#d97706', colorError: '#dc2626', colorInfo: '#0284c7',
    colorText: darkMode.value ? '#fafafa' : '#09090b',
    colorTextSecondary: darkMode.value ? '#a1a1aa' : '#52525b',
    colorBorder: darkMode.value ? '#27272a' : '#e4e4e7',
    colorBgContainer: darkMode.value ? '#111113' : '#ffffff',
    colorBgLayout: darkMode.value ? '#09090b' : '#fafafa',
    borderRadius: 8, borderRadiusLG: 12, controlHeight: 36, controlHeightSM: 32,
    fontSize: 13, fontFamily: 'Inter, Noto Sans SC, Microsoft YaHei, sans-serif',
    boxShadow: '0 8px 32px #09090b14',
  },
}));
